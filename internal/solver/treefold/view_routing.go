package treefold

import (
	"context"
	"slices"

	"grid-layout-engine/internal/limits"
)

// Unfolded siblings occupy disjoint row bands and share the same left edge.
// A trunk in the gap before that edge keeps each branch outside its child subtrees.
func routeUnfoldedTree(ctx context.Context, input Input, view TreeView) ([]TreeBranch, error) {
	branches := []TreeBranch{}
	remaining := limits.GridEdges
	for _, parent := range input.Nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		children := view.Tree[parent.ID].ChildIDs
		if len(children) == 0 {
			continue
		}
		rect := view.Layout.Nodes[parent.ID]
		start := Point{X: rect.Column + rect.Width, Y: rect.Row}
		first := view.Layout.Nodes[children[0]]
		last := view.Layout.Nodes[children[len(children)-1]]
		top, bottom := min(first.Row, start.Y), max(last.Row, start.Y)
		trunk := start.X + 1
		firstSegment, split := 1, 0
		if first.Column == trunk {
			// A one-column gap has no interior grid line. Use the parent's
			// right boundary above and below its two ports.
			trunk = start.X
			firstSegment = 0
			if bottom > start.Y {
				split = 1
			}
		}
		stubWidth := first.Column - trunk
		overhead := bottom - top - split + firstSegment
		if overhead > remaining || stubWidth > (remaining-overhead)/len(children) {
			return nil, ErrResourceLimit
		}
		count := overhead + len(children)*stubWidth
		remaining -= count
		branch := TreeBranch{
			ParentID:  parent.ID,
			GridEdges: make([][2][2]int, 0, count),
		}
		if firstSegment != 0 {
			branch.GridEdges = append(branch.GridEdges, [2][2]int{{start.X, start.Y}, {trunk, start.Y}})
		}
		if firstSegment != 0 || first.Row <= start.Y {
			branch.Ports = append(branch.Ports, TreePort{NodeID: parent.ID, Port: [2]int{start.X, start.Y}})
		}
		if split != 0 {
			branch.Ports = append(branch.Ports, TreePort{NodeID: parent.ID, Port: [2]int{start.X, start.Y + 1}})
		}
		for y := top; y < bottom; y++ {
			if split != 0 && y == start.Y {
				continue
			}
			branch.GridEdges = append(branch.GridEdges, [2][2]int{{trunk, y}, {trunk, y + 1}})
		}
		for _, child := range children {
			rect := view.Layout.Nodes[child]
			for x := trunk; x < rect.Column; x++ {
				branch.GridEdges = append(branch.GridEdges, [2][2]int{{x, rect.Row}, {x + 1, rect.Row}})
			}
			branch.Ports = append(branch.Ports, TreePort{NodeID: child, Port: [2]int{rect.Column, rect.Row}})
		}
		branches = append(branches, branch)
	}
	return branches, nil
}

// Bound the total heuristic search across heights and routing retries.
func newTreeRouteBudget(ctx context.Context) *searchBudget {
	const maxTreeRouteStates = 2_000_000
	return &searchBudget{Context: ctx, Remaining: maxTreeRouteStates}
}

func treeRouteError(ctx context.Context, budget *searchBudget) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if budget.Exhausted() {
		return ErrResourceLimit
	}
	return ErrNoLayoutFound
}

func routeTreeViewKeepingBranches(ctx context.Context, input Input, view TreeView, repair, moving map[string]bool, budget *searchBudget) []TreeBranch {
	positions := make(map[string]Point, len(view.Layout.Nodes))
	widths := make(map[string]int, len(view.Layout.Nodes))
	for id, rect := range view.Layout.Nodes {
		positions[id], widths[id] = Point{X: rect.Column, Y: rect.Row}, rect.Width
	}
	grid := routingGrid{
		Rows: view.Layout.Rows, Right: view.Layout.Columns, Budget: budget,
		SearchLimit: limits.PathStates, Workspace: newRouteWorkspace(), Used: make(map[GridEdge]bool),
	}
	index := addRouterNodes(&grid, input, positions, widths)
	branches := []TreeBranch{}
	occupied := make(map[Point]wireDirections)
	total := 0
	fixed := make(map[string]bool)
	reserve := func(branch TreeBranch) {
		for _, edge := range branch.GridEdges {
			a := Point{X: edge[0][0], Y: edge[0][1]}
			b := Point{X: edge[1][0], Y: edge[1][1]}
			occupied[a] |= wireDirection(a, b)
			occupied[b] |= wireDirection(b, a)
			grid.Used[gridEdge(a, b)] = true
		}
	}
	if len(moving) != 0 {
		for _, branch := range view.Layout.Branches {
			if canKeepTreeBranch(branch, grid, index, moving) {
				fixed[branch.ParentID] = true
				total += len(branch.GridEdges)
				reserve(branch)
				branches = append(branches, branch)
			}
		}
	}
	order := input.Nodes
	if len(repair) != 0 {
		// Give the groups that could not route first use of their new tracks.
		order = slices.Clone(order)
		slices.SortStableFunc(order, func(a, b Node) int {
			if repair[a.ID] == repair[b.ID] {
				return 0
			}
			if repair[a.ID] {
				return -1
			}
			return 1
		})
	}
	var starts, points []Point
	for _, parent := range order {
		if budget.Exhausted() {
			break
		}
		if _, exists := view.Layout.Groups[parent.ID]; !exists || fixed[parent.ID] {
			continue
		}
		branch := TreeBranch{ParentID: parent.ID}
		connected := make(map[Point]bool)
		byColumn := make(map[int][]Point)
		grid.AllowStep = func(from, to Point, incoming, outgoing int) bool {
			if connected[to] {
				return false
			}
			existing := occupied[from]
			direction := wireDirectionMasks[outgoing]
			return existing == 0 || incoming == outgoing &&
				(existing == wireVertical && direction&wireHorizontal != 0 ||
					existing == wireHorizontal && direction&wireVertical != 0)
		}
		portOptions := func(id string, right bool) []Point {
			p := positions[id]
			if right {
				p.X += widths[id]
			}
			return slices.DeleteFunc([]Point{p, {X: p.X, Y: p.Y + 1}}, func(p Point) bool {
				return !grid.Clear(p, index[id])
			})
		}
		parentPorts := portOptions(parent.ID, true)
		lastColumn := -1
		for _, child := range view.Tree[parent.ID].ChildIDs {
			ends := portOptions(child, false)
			starts = append(starts[:0], parentPorts...)
			x := positions[child].X
			starts = append(starts, byColumn[x-1]...)
			starts = append(starts, byColumn[x]...)
			if lastColumn >= 0 && lastColumn < x-1 {
				starts = append(starts, byColumn[lastColumn]...)
			}
			line, ok := grid.Route(starts, ends, index[parent.ID], index[child])
			if !ok {
				continue
			}
			// The path is stored from the child toward its source. Keep only the
			// prefix up to the first point already connected to the parent.
			points = append(points[:0], line.B)
			for i, edge := range line.S {
				next := edge[0]
				if next == points[i] {
					next = edge[1]
				}
				points = append(points, next)
				if connected[next] {
					break
				}
			}
			additional := len(points) - 1
			if !budget.FitsOutput(total, additional) {
				continue
			}
			total += additional
			if !connected[points[additional]] {
				port := TreePort{NodeID: parent.ID, Port: [2]int{line.A.X, line.A.Y}}
				branch.Ports = append(branch.Ports, port)
			}
			for _, point := range points {
				if !connected[point] && grid.Clear(point, -1) {
					// Bound the number of search sources even for tall trees.
					const samplesPerColumn = 8
					if len(byColumn[point.X]) < samplesPerColumn {
						byColumn[point.X] = append(byColumn[point.X], point)
					}
				}
				connected[point] = true
			}
			for _, edge := range line.S[:additional] {
				branch.GridEdges = append(branch.GridEdges, [2][2]int{{edge[0].X, edge[0].Y}, {edge[1].X, edge[1].Y}})
			}
			branch.Ports = append(branch.Ports, TreePort{NodeID: child, Port: [2]int{line.B.X, line.B.Y}})
			lastColumn = x
		}
		reserve(branch)
		if len(branch.GridEdges) > 0 {
			branches = append(branches, branch)
		}
	}
	return branches
}

func canKeepTreeBranch(branch TreeBranch, grid routingGrid, index map[string]int, moving map[string]bool) bool {
	ports := make(map[Point]int, len(branch.Ports))
	for _, port := range branch.Ports {
		if moving[port.NodeID] {
			return false
		}
		ports[Point{X: port.Port[0], Y: port.Port[1]}] = index[port.NodeID]
	}
	for _, edge := range branch.GridEdges {
		for _, end := range edge {
			point := Point{X: end[0], Y: end[1]}
			selected := -1
			if id, ok := ports[point]; ok {
				selected = id
			}
			if !grid.Within(point) || !grid.Clear(point, selected) {
				return false
			}
		}
	}
	return true
}
