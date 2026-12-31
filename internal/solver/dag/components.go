package dag

import (
	"context"
	"math"
	"slices"

	"grid-layout-engine/internal/graph"
	"grid-layout-engine/internal/limits"
)

type dagComponent struct {
	plan  dagPlan
	edges []int
}

func (p dagPlan) components() []dagComponent {
	g := graph.Graph{Nodes: make([]string, len(p.input.Nodes)), Edges: make([]graph.Edge, len(p.input.Edges))}
	for i, node := range p.input.Nodes {
		g.Nodes[i] = node.ID
	}
	for i, e := range p.input.Edges {
		g.Edges[i] = graph.Edge{From: e.U, To: e.V}
	}
	roots := graph.WeakComponents(g)
	index := make(map[int]int)
	var parts []dagComponent
	for i, node := range p.input.Nodes {
		root := roots[node.ID]
		at, exists := index[root]
		if !exists {
			at = len(parts)
			index[root] = at
			parts = append(parts, dagComponent{plan: dagPlan{
				input:  Input{Rows: p.input.Rows, RowGap: p.input.RowGap, ColumnGap: p.input.ColumnGap},
				widths: make(map[string]int), index: make(map[string]int), minimumRows: 1,
			}})
		}
		part := &parts[at].plan
		part.index[node.ID] = len(part.input.Nodes)
		part.input.Nodes = append(part.input.Nodes, node)
		part.widths[node.ID] = p.widths[node.ID]
		part.ranks = append(part.ranks, p.ranks[i])
		part.incoming = append(part.incoming, nil)
		part.outgoing = append(part.outgoing, nil)
	}
	for i, e := range p.input.Edges {
		component := &parts[index[roots[e.U]]]
		part := &component.plan
		local := len(component.edges)
		part.input.Edges = append(part.input.Edges, e)
		u, v := part.index[e.U], part.index[e.V]
		part.outgoing[u] = append(part.outgoing[u], local)
		part.incoming[v] = append(part.incoming[v], local)
		component.edges = append(component.edges, i)
	}
	return parts
}

type dagComponentLayout struct {
	edges []int
	dagCandidate
}

func (p dagPlan) solveComponents(ctx context.Context, parts []dagComponent, preference RowPreference, routing *searchBudget) (dagCandidate, int, error) {
	target := p.input.Rows
	if target == 0 {
		target = preference.Target
	}
	height := target
	pieces := make([]dagComponentLayout, 0, len(parts))
	remaining := limits.GridEdges
	for _, part := range parts {
		var candidate dagCandidate
		if len(part.plan.input.Nodes) == 1 {
			id := part.plan.input.Nodes[0].ID
			candidate = dagCandidate{
				layout: Layout{Widths: part.plan.widths, Positions: map[string]Point{id: {}}},
				score:  DAGMetrics{Columns: part.plan.widths[id]}, canvas: 1, occupied: 1,
			}
		} else {
			var err error
			candidate, _, err = part.plan.solve(ctx, preference, routing)
			if err != nil {
				return dagCandidate{}, target, err
			}
			candidate = normalizeDAG(candidate)
		}
		remaining -= candidate.layout.OutputSegments()
		if remaining < 0 {
			return dagCandidate{}, target, ErrResourceLimit
		}
		height = max(height, candidate.occupied)
		pieces = append(pieces, dagComponentLayout{edges: part.edges, dagCandidate: candidate})
	}
	// Place wider components first so the earliest shelf that fits never
	// has to grow horizontally when another component joins it.
	slices.SortStableFunc(pieces, func(a, b dagComponentLayout) int {
		return b.score.Columns - a.score.Columns
	})
	type shelf struct{ x, bottom int }
	var shelves []shelf
	right := 0
	result := Layout{Positions: make(map[string]Point, len(p.ranks)), Widths: make(map[string]int, len(p.ranks)), Lines: make([]Line, len(p.input.Edges))}
	for _, piece := range pieces {
		if err := ctx.Err(); err != nil {
			return dagCandidate{}, target, err
		}
		at := Point{}
		placed := false
		gap := max(1, p.input.RowGap)
		for i, s := range shelves {
			if gap <= height-s.bottom && piece.occupied <= height-s.bottom-gap {
				at = Point{X: s.x, Y: s.bottom + gap}
				shelves[i].bottom = at.Y + piece.occupied
				placed = true
				break
			}
		}
		if !placed {
			if len(shelves) != 0 {
				gap := max(1, p.input.ColumnGap)
				if gap > math.MaxInt-right {
					return dagCandidate{}, target, ErrResourceLimit
				}
				right += gap
			}
			if piece.score.Columns > math.MaxInt-right {
				return dagCandidate{}, target, ErrResourceLimit
			}
			at.X = right
			shelves = append(shelves, shelf{x: at.X, bottom: piece.occupied})
			right += piece.score.Columns
		}
		translateDAG(&piece.layout, at.X, at.Y)
		for id, pos := range piece.layout.Positions {
			result.Positions[id] = pos
			result.Widths[id] = piece.layout.Widths[id]
		}
		for local, global := range piece.edges {
			result.Lines[global] = piece.layout.Lines[local]
		}
	}
	candidate, err := p.validateCandidate(ctx, height, result)
	return candidate, target, err
}

func translateDAG(result *Layout, dx, dy int) {
	if dx == 0 && dy == 0 {
		return
	}
	for id, point := range result.Positions {
		result.Positions[id] = Point{X: point.X + dx, Y: point.Y + dy}
	}
	for i := range result.Lines {
		line := &result.Lines[i]
		line.A = Point{X: line.A.X + dx, Y: line.A.Y + dy}
		line.B = Point{X: line.B.X + dx, Y: line.B.Y + dy}
		for j := range line.S {
			for k := range line.S[j] {
				point := &line.S[j][k]
				point.X += dx
				point.Y += dy
			}
		}
	}
}

func normalizeDAG(candidate dagCandidate) dagCandidate {
	translateDAG(&candidate.layout, 0, -candidate.top)
	candidate.top = 0
	candidate.canvas = candidate.occupied
	return candidate
}
