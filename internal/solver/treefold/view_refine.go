package treefold

import (
	"context"
	"maps"
	"slices"
)

// Try moving a parent toward its children without shifting any subtree.
func balanceTreeFold(ctx context.Context, input Input, view TreeView, routing *searchBudget) (TreeView, error) {
	type move struct {
		id  string
		row int
	}
	var moves []move
	imbalance := visitOneSidedTreeBranches(view, func(id string, row int) {
		moves = append(moves, move{id, row})
	})
	if len(moves) == 0 {
		return view, ctx.Err()
	}
	input.Rows = view.Layout.Rows
	rowGap, columnGap := input.RowGap, max(1, input.ColumnGap)
	if view.usesTracks {
		rowGap = max(1, rowGap)
	}
	index := indexTreeRows(view.Layout.Nodes)
	checks, routes := 32<<10, 4
	const maxMoves = 16
	for _, move := range moves[:min(maxMoves, len(moves))] {
		if err := ctx.Err(); err != nil {
			return view, err
		}
		if checks == 0 || routes == 0 || routing.Exhausted() {
			break
		}
		rect := view.Layout.Nodes[move.id]
		moving := map[string]bool{move.id: true}
		if !index.subtreeFits(view, []string{move.id}, moving, 0, move.row-rect.Row, rowGap, columnGap, &checks) {
			continue
		}
		candidate := view
		candidate.Layout.Nodes = maps.Clone(view.Layout.Nodes)
		rect.Row = move.row
		candidate.Layout.Nodes[move.id] = rect
		nextImbalance := treeBranchImbalance(candidate)
		if nextImbalance >= imbalance {
			continue
		}
		candidate.Layout.Branches = routeTreeViewKeepingBranches(ctx, input, candidate, nil, moving, routing)
		routes--
		if occupiedTreeRows(candidate) > occupiedTreeRows(view) || ValidateTreeView(candidate, rowGap, columnGap) != nil {
			continue
		}
		if view.usesTracks && treeTrackRowSkew(candidate) > treeTrackRowSkew(view) {
			continue
		}
		candidate.Layout.Groups = maps.Clone(view.Layout.Groups)
		treeRefitBounds(input, &candidate)
		index = indexTreeRows(candidate.Layout.Nodes)
		view, imbalance = candidate, nextImbalance
	}
	return view, ctx.Err()
}

type treeFoldRefit struct {
	parent, id  string
	rows, width int
}

// Try to reclaim a column by reshaping one of two consecutive sibling subtrees.
func refineTreeFold(ctx context.Context, input Input, widths map[string]int, baseline TreeView, rowGap, columnGap int, repair map[string]bool, routing *searchBudget) (TreeView, error) {
	if input.Rows == 0 {
		return baseline, ctx.Err()
	}
	var candidates []treeFoldRefit
	for _, node := range input.Nodes {
		group, exists := baseline.Layout.Groups[node.ID]
		if !exists || group.Column+group.Width < baseline.Layout.Columns {
			continue
		}
		rowsAvailable := input.Rows - group.Row
		children := baseline.Tree[node.ID].ChildIDs
		for i := 1; i < len(children); i++ {
			a, b := children[i-1], children[i]
			left, hasLeft := baseline.Layout.Groups[a]
			right, hasRight := baseline.Layout.Groups[b]
			if !hasLeft || !hasRight || baseline.Layout.Nodes[a].Column >= baseline.Layout.Nodes[b].Column {
				continue
			}
			// The two shapes must fit in a column of the same height.
			if rows := rowsAvailable - left.Height - rowGap; rows >= 2 && rows < right.Height {
				candidates = append(candidates, treeFoldRefit{node.ID, b, rows, right.Width})
			}
			if rows := rowsAvailable - right.Height - rowGap; rows >= 2 && rows < left.Height {
				candidates = append(candidates, treeFoldRefit{node.ID, a, rows, left.Width})
			}
		}
	}
	slices.SortStableFunc(candidates, func(a, b treeFoldRefit) int { return b.width - a.width })
	const maxRefits = 3
	result := baseline
	for _, candidate := range candidates[:min(maxRefits, len(candidates))] {
		if routing.Exhausted() {
			break
		}
		alternative, routed, err := placeTreeFold(ctx, input, widths, result, rowGap, columnGap, repair, &candidate, routing)
		if err == nil && routed == len(input.Edges) && occupiedTreeRows(alternative) <= occupiedTreeRows(result) &&
			preferTreeView(alternative, result) {
			result = alternative
		}
		if err := ctx.Err(); err != nil {
			return TreeView{}, err
		}
	}
	budget := treeCompactionBudget{checks: 128 << 10, routes: 4}
	return compactTreeFoldSubtrees(ctx, input, result, rowGap, columnGap, repair, false, &budget, routing)
}

func treeRefitBounds(input Input, view *TreeView) int {
	bounds := make(map[string]TreeRect, len(input.Nodes))
	for i := len(input.Nodes) - 1; i >= 0; i-- {
		id := input.Nodes[i].ID
		node := view.Layout.Nodes[id]
		right, top, bottom := node.Column+node.Width, node.Row, node.Row+1
		if group, exists := view.Layout.Groups[id]; exists {
			low, high, far := view.Layout.Rows, 0, group.Column
			for _, child := range view.Tree[id].ChildIDs {
				b := bounds[child]
				low, high, far = min(low, b.Row), max(high, b.Row+b.Height), max(far, b.Column+b.Width)
			}
			group.Row, group.Height, group.Width = low, high-low, far-group.Column
			view.Layout.Groups[id] = group
			right, top, bottom = max(right, far), min(top, low), max(bottom, high)
		}
		bounds[id] = TreeRect{Column: node.Column, Row: top, Width: right - node.Column, Height: bottom - top}
	}
	return bounds[view.RootID].Width + bounds[view.RootID].Column
}
