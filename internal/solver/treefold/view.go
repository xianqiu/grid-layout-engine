package treefold

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"grid-layout-engine/internal/graph"
	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/limits"
	"grid-layout-engine/internal/packing"
)

type treeViewBlock struct {
	width, height           int
	groupWidth, groupHeight int
	children                []Point
}

// BuildTreeView places a rooted tree.
func BuildTreeView(ctx context.Context, input Input) (TreeView, error) {
	return buildTreeView(ctx, input, false)
}

var errInvalidTreeCandidate = errors.New("generated invalid tree layout")

func invalidTreeCandidate(err error) error {
	return fmt.Errorf("%w: %w: %v", ErrNoLayoutFound, errInvalidTreeCandidate, err)
}

type preparedTree struct {
	root      string
	nodes     []Node
	items     map[string]TreeItem
	widths    map[string]int
	trackRows int
}

func buildTreeView(ctx context.Context, input Input, useTracks bool) (TreeView, error) {
	tree, err := prepareTree(ctx, input)
	if err != nil {
		return TreeView{}, err
	}
	return tree.solve(ctx, input, useTracks, newTreeRouteBudget(ctx))
}

func prepareTree(ctx context.Context, input Input) (preparedTree, error) {
	if err := ctx.Err(); err != nil {
		return preparedTree{}, err
	}
	if len(input.Nodes) > limits.Nodes || len(input.Edges) > limits.LayoutEdges {
		return preparedTree{}, ErrInputLimit
	}
	validation := input
	if validation.Rows == 0 {
		validation.Rows = 1
	}
	minimums, err := grid.ValidateNodes(validation)
	if err != nil {
		return preparedTree{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	if len(input.Nodes) == 0 || len(input.Edges) != len(input.Nodes)-1 {
		return preparedTree{}, fmt.Errorf("%w: expected a rooted tree", ErrInvalidInput)
	}
	if len(input.FixedPositions) != 0 {
		return preparedTree{}, fmt.Errorf("%w: tree view requires automatic positions", ErrInvalidInput)
	}
	g := graph.Graph{Nodes: make([]string, len(input.Nodes)), Edges: make([]graph.Edge, len(input.Edges))}
	for i, node := range input.Nodes {
		g.Nodes[i] = node.ID
	}
	for i, edge := range input.Edges {
		g.Edges[i] = graph.Edge{From: edge.U, To: edge.V}
	}
	order, err := graph.TopologicalSort(ctx, g)
	if err != nil {
		if ctx.Err() != nil {
			return preparedTree{}, ctx.Err()
		}
		return preparedTree{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	input.Nodes = slices.Clone(input.Nodes)
	slices.SortFunc(input.Nodes, func(a, b Node) int { return order[a.ID] - order[b.ID] })
	root := input.Nodes[0].ID
	tree := make(map[string]TreeItem, len(input.Nodes))
	for _, node := range input.Nodes {
		tree[node.ID] = TreeItem{ChildIDs: []string{}}
	}
	parents := make(map[string]bool, len(input.Edges))
	for _, edge := range input.Edges {
		if parents[edge.V] {
			return preparedTree{}, fmt.Errorf("%w: node %q has multiple parents", ErrInvalidInput, edge.V)
		}
		parents[edge.V] = true
		item := tree[edge.U]
		item.ChildIDs = append(item.ChildIDs, edge.V)
		tree[edge.U] = item
	}
	return preparedTree{root: root, nodes: input.Nodes, items: tree, widths: minimums, trackRows: minimumTreeTrackRows(input, tree)}, nil
}

func (tree preparedTree) solve(ctx context.Context, input Input, useTracks bool, budget *searchBudget) (TreeView, error) {
	input.Nodes = tree.nodes
	minimums := tree.widths
	newView := func() TreeView {
		return TreeView{
			RootID: tree.root,
			Tree:   tree.items,
			Layout: TreePlacement{Nodes: make(map[string]TreeRect), Groups: make(map[string]TreeRect)},
		}
	}
	if useTracks {
		if input.Rows < tree.trackRows {
			return TreeView{}, ErrNoLayoutFound
		}
		try := func(ordered bool) (TreeView, bool, error) {
			var usedPartition bool
			view, err := placeTreeWithTracks(ctx, input, minimums, newView(), ordered, false, &usedPartition)
			if err == nil {
				if invalid := ValidateTreeView(view, max(1, input.RowGap), max(1, input.ColumnGap)); invalid != nil {
					err = invalidTreeCandidate(invalid)
				}
			}
			return view, usedPartition, err
		}
		candidate, changed, candidateErr := try(true)
		if candidateErr == nil && !changed {
			return candidate, nil
		}
		if err := ctx.Err(); err != nil {
			return TreeView{}, err
		}
		baseline, _, baselineErr := try(false)
		if candidateErr == nil && (grid.IsRowSearchFailure(baselineErr) ||
			baselineErr == nil && occupiedTreeRows(candidate) <= occupiedTreeRows(baseline) && preferTreeView(candidate, baseline)) {
			return candidate, nil
		}
		if baselineErr != nil && grid.IsRowSearchFailure(candidateErr) {
			baselineErr = errors.Join(baselineErr, candidateErr)
		}
		return baseline, baselineErr
	}
	if input.Rows != 0 && budget.Exhausted() {
		return TreeView{}, treeRouteError(ctx, budget)
	}
	rowGap := input.RowGap
	if input.Rows == 0 {
		rowGap = max(1, rowGap)
	}
	columnGap := max(1, input.ColumnGap)
	view, routed, err := placeTreeFold(ctx, input, minimums, newView(), rowGap, columnGap, nil, nil, budget)
	if err != nil && !errors.Is(err, errInvalidTreeCandidate) {
		return view, err
	}
	if err == nil && routed == len(input.Edges) {
		return refineTreeFold(ctx, input, minimums, view, rowGap, columnGap, nil, budget)
	}
	if columnGap == math.MaxInt {
		return TreeView{}, errors.Join(ErrNoLayoutFound, err)
	}
	failure := err
	// Retry only where a family failed to route or its incoming edge failed.
	repair := make(map[string]bool)
	for _, edge := range view.Layout.unrouted {
		repair[edge.ParentID] = true
		repair[edge.ChildID] = true
	}
	if len(repair) != 0 {
		retry, count, err := placeTreeFold(ctx, input, minimums, newView(), rowGap, columnGap, repair, nil, budget)
		if err == nil && count == len(input.Edges) {
			return refineTreeFold(ctx, input, minimums, retry, rowGap, columnGap, repair, budget)
		}
		if budget.Exhausted() {
			return TreeView{}, treeRouteError(ctx, budget)
		}
		failure = errors.Join(failure, err)
	}
	// Cross-subtree conflicts may survive a local repair. A wider corridor
	// is still preferable to increasing canvas height when it yields a full layout.
	wideRepair := make(map[string]bool, len(view.Layout.Groups))
	hasNewGroup := false
	for id := range view.Layout.Groups {
		wideRepair[id] = true
		hasNewGroup = hasNewGroup || !repair[id]
	}
	if hasNewGroup {
		retry, retryRouted, err := placeTreeFold(ctx, input, minimums, newView(), rowGap, columnGap, wideRepair, nil, budget)
		if err == nil && retryRouted == len(input.Edges) {
			// A single extra row can change a fold even when the resulting
			// geometry fits the original canvas.
			if input.Rows < math.MaxInt {
				nearby := input
				nearby.Rows++
				alternative, routed, err := placeTreeFold(ctx, nearby, minimums, newView(), rowGap, columnGap, repair, nil, budget)
				if err == nil && routed == len(input.Edges) &&
					preferTreeView(alternative, retry) && fitTreeViewRows(&alternative, input.Rows) {
					return alternative, nil
				}
				if err := ctx.Err(); err != nil {
					return TreeView{}, err
				}
			}
			return retry, nil
		}
		failure = errors.Join(failure, err)
	}
	if err := ctx.Err(); err != nil {
		return TreeView{}, err
	}
	return TreeView{}, fmt.Errorf("no complete tree layout found within %d rows: %w", input.Rows, errors.Join(ErrNoLayoutFound, failure))
}

func placeTreeFold(ctx context.Context, input Input, minimums map[string]int, view TreeView, rowGap, columnGap int, repair map[string]bool, refit *treeFoldRefit, budget *searchBudget) (TreeView, int, error) {
	root, tree := view.RootID, view.Tree
	gapBeforeChildren := func(id string) int {
		if repair[id] {
			return columnGap + 1
		}
		return columnGap
	}
	caps := map[string]int{}
	var family map[string]bool
	if refit != nil {
		family = map[string]bool{refit.parent: true}
		caps[refit.id] = refit.rows
		for _, node := range input.Nodes {
			if !family[node.ID] {
				continue
			}
			for _, child := range tree[node.ID].ChildIDs {
				family[child] = true
				if limit := caps[node.ID]; limit != 0 {
					caps[child] = limit
				}
			}
		}
	}
	blocks := make(map[string]treeViewBlock, len(input.Nodes))
	for i := len(input.Nodes) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return TreeView{}, 0, err
		}
		id := input.Nodes[i].ID
		if family != nil && !family[id] {
			continue
		}
		block := treeViewBlock{width: minimums[id], height: 1}
		if len(tree[id].ChildIDs) != 0 {
			var err error
			limit := input.Rows
			if caps[id] > 0 {
				limit = caps[id]
			}
			block, err = packTreeViewChildren(block, tree[id].ChildIDs, blocks, limit, rowGap, gapBeforeChildren(id), repair[id])
			if err != nil {
				return TreeView{}, 0, err
			}
		}
		blocks[id] = block
	}

	origins := make(map[string]Point)
	if refit == nil {
		view.Layout.Columns, view.Layout.Rows = blocks[root].width, input.Rows
		if input.Rows == 0 {
			view.Layout.Rows = blocks[root].height
		}
		origins[root] = Point{Y: (view.Layout.Rows - blocks[root].height) / 2}
	} else {
		group := view.Layout.Groups[refit.parent]
		if blocks[refit.parent].groupWidth >= group.Width || blocks[refit.parent].height > input.Rows-group.Row {
			return TreeView{}, 0, nil
		}
		view.Layout.Nodes = maps.Clone(view.Layout.Nodes)
		view.Layout.Groups = maps.Clone(view.Layout.Groups)
		origins[refit.parent] = Point{X: view.Layout.Nodes[refit.parent].Column, Y: group.Row}
	}
	for _, node := range input.Nodes {
		id := node.ID
		origin, exists := origins[id]
		if !exists {
			continue
		}
		block := blocks[id]
		if refit == nil || id != refit.parent {
			view.Layout.Nodes[id] = TreeRect{Column: origin.X, Row: origin.Y + (block.height-1)/2, Width: minimums[id]}
		}
		if len(block.children) == 0 {
			continue
		}
		groupColumn := origin.X + minimums[id] + gapBeforeChildren(id)
		view.Layout.Groups[id] = TreeRect{Column: groupColumn, Row: origin.Y, Width: block.groupWidth, Height: block.groupHeight}
		for i, child := range tree[id].ChildIDs {
			offset := block.children[i]
			origins[child] = Point{X: groupColumn + offset.X, Y: origin.Y + offset.Y}
		}
	}
	if refit != nil {
		width := treeRefitBounds(input, &view)
		if width >= view.Layout.Columns {
			return TreeView{}, 0, nil
		}
		view.Layout.Columns = width
	}
	if input.Rows == 0 {
		branches, err := routeUnfoldedTree(ctx, input, view)
		view.Layout.Branches = branches
		if err == nil {
			if invalid := ValidateTreeView(view, rowGap, columnGap); invalid != nil {
				return TreeView{}, 0, invalidTreeCandidate(invalid)
			}
		}
		return view, len(input.Edges), err
	}
	view.Layout.Branches = routeTreeViewKeepingBranches(ctx, input, view, repair, nil, budget)
	view.Layout.unrouted = nil
	connected := make(map[string]bool, len(input.Edges))
	for _, branch := range view.Layout.Branches {
		for _, port := range branch.Ports {
			if port.NodeID != branch.ParentID {
				connected[port.NodeID] = true
			}
		}
	}
	for _, edge := range input.Edges {
		if !connected[edge.V] {
			view.Layout.unrouted = append(view.Layout.unrouted, treeConnection{ParentID: edge.U, ChildID: edge.V})
		}
	}
	if len(connected) == len(input.Edges) {
		if err := ValidateTreeView(view, rowGap, columnGap); err != nil {
			return view, 0, invalidTreeCandidate(err)
		}
	} else if budget.Exhausted() {
		return view, len(connected), treeRouteError(ctx, budget)
	}
	return view, len(connected), ctx.Err()
}

func packTreeViewChildren(block treeViewBlock, children []string, blocks map[string]treeViewBlock, rows, rowGap, columnGap int, reserveTracks bool) (treeViewBlock, error) {
	bypassRows := 0
	if reserveTracks {
		bypassRows = 4
	}
	packed, ok := packing.PackOrderedChildren(block.width, len(children), rows, rowGap, columnGap, 6, bypassRows, func(i int) packing.ChildShape {
		child := blocks[children[i]]
		return packing.ChildShape{Width: child.width, Height: child.height, GroupHeight: child.groupHeight}
	})
	if !ok {
		return treeViewBlock{}, fmt.Errorf("%w: tree view coordinates overflow", ErrResourceLimit)
	}
	block.width, block.height = packed.Width, packed.Height
	block.groupWidth, block.groupHeight = packed.GroupWidth, packed.GroupHeight
	block.children = make([]Point, len(packed.Offsets))
	for i, offset := range packed.Offsets {
		block.children[i] = Point(offset)
	}
	return block, nil
}
