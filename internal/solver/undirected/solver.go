// Package undirected places and packs connected components of undirected graphs.
package undirected

import (
	"context"
	"slices"

	"grid-layout-engine/internal/graph"
	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
	"grid-layout-engine/internal/limits"
	"grid-layout-engine/internal/packing"
)

type Score struct{ Columns, Crossings, Bends, GridEdges int }

func (s Score) better(crowding int, best Score, bestCrowding int) bool {
	if (crowding == 0) != (bestCrowding == 0) {
		return crowding == 0
	}
	if s.Columns != best.Columns {
		return s.Columns < best.Columns
	}
	if s.Crossings != best.Crossings {
		return s.Crossings < best.Crossings
	}
	if s.Bends != best.Bends {
		return s.Bends < best.Bends
	}
	if s.GridEdges != best.GridEdges {
		return s.GridEdges < best.GridEdges
	}
	return crowding < bestCrowding
}

type workBudget struct {
	remaining    int
	limitReached bool
}
type placement struct {
	positions map[string]grid.Point
	widths    map[string]int
	right     int
}
type undirectedComponent struct {
	input       grid.Input
	edgeIndices []int
}

type plan struct {
	input      grid.Input
	widths     map[string]int
	neighbors  map[string][]string
	components []undirectedComponent
}

func newPlan(input grid.Input, widths map[string]int) *plan {
	p := &plan{input: input, widths: widths, neighbors: make(map[string][]string)}
	g := graph.Graph{Nodes: make([]string, len(input.Nodes)), Edges: make([]graph.Edge, len(input.Edges))}
	for i, node := range input.Nodes {
		g.Nodes[i] = node.ID
	}
	for i, edge := range input.Edges {
		p.neighbors[edge.U] = append(p.neighbors[edge.U], edge.V)
		p.neighbors[edge.V] = append(p.neighbors[edge.V], edge.U)
		g.Edges[i] = graph.Edge{From: edge.U, To: edge.V}
	}
	roots := graph.WeakComponents(g)
	owners := make(map[int]int)
	for _, node := range input.Nodes {
		root := roots[node.ID]
		if _, ok := owners[root]; !ok {
			owners[root] = len(p.components)
			p.components = append(p.components, undirectedComponent{input: grid.Input{RowGap: input.RowGap, ColumnGap: input.ColumnGap}})
		}
		component := &p.components[owners[root]]
		component.input.Nodes = append(component.input.Nodes, node)
		if node.Width == 0 {
			// An interior port offers one exit and a corner offers two.
			p.widths[node.ID] = max(p.widths[node.ID], (len(p.neighbors[node.ID])-5)/2)
		}
	}
	for i, edge := range input.Edges {
		component := &p.components[owners[roots[edge.U]]]
		component.input.Edges = append(component.input.Edges, edge)
		component.edgeIndices = append(component.edgeIndices, i)
	}
	return p
}

func (p plan) solve(ctx context.Context, rows int) (grid.Layout, int, error) {
	if rows > 4096 || p.input.ColumnGap > 1<<16 {
		return grid.Layout{}, 0, grid.ErrResourceLimit
	}
	budget := &workBudget{remaining: 6_000_000}
	blocks := make([]block, 0, len(p.components))
	columns := 0
	remaining := limits.GridEdges
	for _, component := range p.components {
		if err := ctx.Err(); err != nil {
			return grid.Layout{}, 0, err
		}
		block, ok := p.placeComponent(ctx, component, rows, budget)
		if !ok {
			if ctx.Err() != nil {
				return grid.Layout{}, 0, ctx.Err()
			}
			if budget.remaining == 0 || budget.limitReached {
				return grid.Layout{}, 0, grid.ErrResourceLimit
			}
			return grid.Layout{}, 0, grid.ErrNoLayoutFound
		}
		if block.width > (1<<20)-columns-max(1, p.input.ColumnGap) {
			return grid.Layout{}, 0, grid.ErrResourceLimit
		}
		remaining -= block.result.OutputSegments()
		if remaining < 0 {
			return grid.Layout{}, 0, grid.ErrResourceLimit
		}
		columns += block.width + max(1, p.input.ColumnGap)
		blocks = append(blocks, block)
	}
	columns -= max(1, p.input.ColumnGap)
	result, right := p.packComponents(blocks, rows, columns, ctx)
	return result, right, ctx.Err()
}

func (p plan) placeComponent(ctx context.Context, component undirectedComponent, rows int, budget *workBudget) (block, bool) {
	input := component.input
	input.Rows = rows
	widths := make(map[string]int, len(input.Nodes))
	ids := make([]string, len(input.Nodes))
	for i, node := range input.Nodes {
		ids[i], widths[node.ID] = node.ID, p.widths[node.ID]
	}
	if len(ids) == 1 {
		return block{nodes: ids, result: grid.Layout{Positions: map[string]grid.Point{ids[0]: {}}, Widths: widths}, width: widths[ids[0]], height: 1}, true
	}
	root := ids[0]
	for _, id := range ids {
		if len(p.neighbors[id]) > len(p.neighbors[root]) {
			root = id
		}
	}
	hubOrder := p.breadthOrder(root)
	endOrder := p.breadthOrder(hubOrder[len(hubOrder)-1])
	branched := len(p.neighbors[root]) > 2
	type option struct {
		order     []string
		clearance int
	}
	options := []option{{hubOrder, 1}, {endOrder, 1}, {hubOrder, 2}, {endOrder, 2}, {hubOrder, 4}, {endOrder, 4}, {hubOrder, 6}}
	var best block
	var bestScore Score
	bestCrowding := 0
	localEdges := make([]int, len(input.Edges))
	for i := range localEdges {
		localEdges[i] = i
	}
	priority := make([]int, 0, len(input.Edges))
	for i, e := range input.Edges {
		if max(len(p.neighbors[e.U]), len(p.neighbors[e.V])) > 4 {
			priority = append(priority, i)
		}
	}
	slices.SortStableFunc(priority, func(a, b int) int {
		e, f := input.Edges[a], input.Edges[b]
		return max(len(p.neighbors[f.U]), len(p.neighbors[f.V])) - max(len(p.neighbors[e.U]), len(p.neighbors[e.V]))
	})
	priority = priority[:min(128, len(priority))]
	for _, opt := range options {
		allowance := min(340_000, budget.remaining)
		if allowance == 0 || ctx.Err() != nil {
			break
		}
		place := placeUndirectedColumns(input, opt.order, widths, opt.clearance)
		if place.right == 0 {
			continue
		}
		trial := &gridroute.Budget{Context: ctx, Remaining: allowance}
		lines, ok := gridroute.RouteFixed(ctx, rows, place.right, input.Nodes, input.Edges,
			place.positions, widths, trial, priority, []grid.Line(nil), false, nil)
		budget.remaining -= allowance - trial.Remaining
		budget.limitReached = budget.limitReached || trial.LimitReached || trial.Remaining == 0 || ctx.Err() != nil
		if !ok {
			continue
		}
		result := grid.Layout{Positions: place.positions, Widths: widths, Lines: lines}
		candidate := block{nodes: ids, edges: localEdges, result: result}
		candidate.measure()
		input.Rows = rows
		measured, err := gridroute.ValidateLayout(ctx, input, result, widths, false)
		if err != nil {
			continue
		}
		score := Score(measured.Metrics)
		crowding := 0
		if branched {
			crowding = grid.RowCrowding(result.Positions, rows)
		}
		if best.width == 0 || score.better(crowding, bestScore, bestCrowding) {
			best, bestScore, bestCrowding = candidate, score, crowding
			if !branched && bestScore.Crossings == 0 && len(input.Edges) == len(ids)-1 {
				break
			}
		}
	}
	if best.width == 0 {
		tracks, err := gridroute.AssignTracks(ctx, input.Nodes, input.Edges, endOrder, widths, trackBand, false, false)
		if err != nil || tracks.Rows() > rows {
			return best, false
		}
		positions, lines, _, err := gridroute.DrawTracks[grid.Point, grid.GridEdge, grid.Line](ctx, tracks, rows, input.RowGap, input.ColumnGap, nil)
		result := grid.Layout{Positions: positions, Widths: tracks.Widths(), Lines: lines}
		if err != nil {
			return best, false
		}
		input.Rows = rows
		if _, err := gridroute.ValidateLayout(ctx, input, result, widths, false); err != nil {
			return best, false
		}
		best = block{nodes: ids, edges: localEdges, result: result}
		best.measure()
	}
	best.edges = component.edgeIndices
	return best, true
}

const trackBand = 3

// The bounded row policy uses this track layout as a feasible-height probe.
func (p plan) trackHeight(ctx context.Context) int {
	height := 1
	for _, component := range p.components {
		if ctx.Err() != nil {
			break
		}
		if len(component.input.Edges) == 0 {
			continue
		}
		root := component.input.Nodes[0].ID
		for _, node := range component.input.Nodes {
			if len(p.neighbors[node.ID]) > len(p.neighbors[root]) {
				root = node.ID
			}
		}
		order := p.breadthOrder(root)
		tracks, err := gridroute.AssignTracks(ctx, component.input.Nodes, component.input.Edges,
			p.breadthOrder(order[len(order)-1]), p.widths, trackBand, false, false)
		if err == nil {
			height = max(height, tracks.Rows())
		}
	}
	return height
}

func (p plan) breadthOrder(root string) []string {
	order := []string{root}
	seen := map[string]bool{root: true}
	for i := 0; i < len(order); i++ {
		for _, next := range p.neighbors[order[i]] {
			if !seen[next] {
				seen[next] = true
				order = append(order, next)
			}
		}
	}
	return order
}

func placeUndirectedColumns(input grid.Input, order []string, widths map[string]int, clearance int) placement {
	rows := input.Rows
	margin := min(clearance, (rows-1)/2)
	step := max(min(input.RowGap, rows-1)+1, clearance+1)
	perColumn := 1 + (rows-1-2*margin)/step
	gap := max(input.ColumnGap, clearance)
	positions := make(map[string]grid.Point, len(order))
	x := gap
	for start := 0; start < len(order); start += perColumn {
		ids := order[start:min(start+perColumn, len(order))]
		top := (rows - 1 - (len(ids)-1)*step) / 2
		width := 0
		for j, id := range ids {
			y := j
			if (start/perColumn)%2 != 0 {
				y = len(ids) - 1 - j
			}
			positions[id] = grid.Point{X: x, Y: top + y*step}
			width = max(width, widths[id])
		}
		if width > (1<<20)-x-gap {
			return placement{}
		}
		x += width + gap
	}
	return placement{positions: positions, widths: widths, right: x}
}

func (p plan) packComponents(blocks []block, rows, columns int, ctx context.Context) (grid.Layout, int) {
	slices.SortStableFunc(blocks, func(a, b block) int { return b.width - a.width })
	items := make([]packing.Item, len(blocks))
	for i, block := range blocks {
		items[i] = packing.Item{Rows: block.footprint(), Width: block.width, Top: 0, Bottom: rows}
	}
	offsets, status := packing.PackGrid(ctx, columns, make([][]packing.Span, rows+1), items, max(0, p.input.ColumnGap-1), min(rows, max(0, p.input.RowGap-1)), 3_000_000)
	result := grid.Layout{Positions: make(map[string]grid.Point, len(p.input.Nodes)), Widths: make(map[string]int, len(p.input.Nodes)), Lines: make([]grid.Line, len(p.input.Edges))}
	right, x := 0, 0
	for i, block := range blocks {
		at := grid.Point{X: x, Y: (rows - block.height) / 2}
		if status == packing.Placed {
			at = grid.Point(offsets[i])
		}
		move := func(point grid.Point) grid.Point {
			return grid.Point{X: point.X + at.X - block.left, Y: point.Y + at.Y - block.top}
		}
		for _, id := range block.nodes {
			result.Positions[id] = move(block.result.Positions[id])
			result.Widths[id] = block.result.Widths[id]
		}
		for j, index := range block.edges {
			line := block.result.Lines[j]
			for k, e := range line.S {
				line.S[k] = grid.GridEdge{move(e[0]), move(e[1])}
			}
			line.A, line.B = move(line.A), move(line.B)
			result.Lines[index] = line
		}
		right = max(right, at.X+block.width)
		x += block.width + max(1, p.input.ColumnGap)
	}
	return result, right
}
