package dag

import (
	"context"
	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
	"maps"
	"slices"
)

// Give backtracking wires an earlier turn at reserving grid edges. Keep the
// original placement and accept a reroute only on the full DAG objective.
func (p dagPlan) refineDAGDetours(ctx context.Context, best dagCandidate) dagCandidate {
	if len(p.input.Edges) > 256 {
		return best
	}
	budget := &searchBudget{Context: ctx, Remaining: 350_000}
	for range 3 {
		next := p.tryDAGDetours(ctx, best, budget)
		if !next.betterThan(best) {
			break
		}
		best = next
	}
	return best
}

func (p dagPlan) tryDAGDetours(ctx context.Context, best dagCandidate, budget *searchBudget) dagCandidate {
	type detour struct{ edge, overrun int }
	var detours []detour
	for i, line := range best.layout.Lines {
		minX, maxX := line.A.X, line.B.X
		for _, segment := range line.S {
			minX = min(minX, segment[0].X, segment[1].X)
			maxX = max(maxX, segment[0].X, segment[1].X)
		}
		overrun := (line.A.X - minX) + (maxX - line.B.X)
		if overrun > 0 {
			detours = append(detours, detour{i, overrun})
		}
	}
	slices.SortStableFunc(detours, func(a, b detour) int { return b.overrun - a.overrun })
	place := nodePlacement{positions: best.layout.Positions, widths: best.layout.Widths, right: best.score.Columns}
	for _, trial := range detours[:min(6, len(detours))] {
		if budget.Exhausted() {
			break
		}
		for _, port := range []int{-1, 0, 1} {
			retained := p.detourNeighbors(best, place, budget, trial.edge, port)
			if retained == nil {
				continue
			}
			result, ok := p.routeDAGWithPriority(ctx, best.canvas, place, budget, []int{trial.edge}, retained)
			if !ok {
				continue
			}
			candidate, err := p.validateCandidate(ctx, best.canvas, result)
			if err == nil && candidate.betterThan(best) {
				best = candidate
				break
			}
		}
		edge := p.input.Edges[trial.edge]
		best = p.shiftDetourEndpoint(ctx, best, budget, trial.edge, detours[0].edge, edge.V)
		best = p.shiftDetourEndpoint(ctx, best, budget, trial.edge, detours[0].edge, edge.U)
		place = nodePlacement{positions: best.layout.Positions, widths: best.layout.Widths, right: best.score.Columns}
	}
	return best
}

// Reserve untouched wires and release the ones along the obstacle-only path.
func (p dagPlan) detourNeighbors(best dagCandidate, place nodePlacement, budget *searchBudget, edgeIndex, port int) []Line {
	edge := p.input.Edges[edgeIndex]
	idealPath, ok := gridroute.ObstaclePath[Point, GridEdge](best.canvas, place.right, p.input.Nodes, place.positions, place.widths, budget, edge.U, edge.V, port)
	ideal := Line(idealPath)
	if !ok || len(ideal.S) >= len(best.layout.Lines[edgeIndex].S) {
		return nil
	}
	points := make(map[Point]gridroute.WireDirections)
	gridroute.LineDirections(idealPath, points)
	used := make(map[GridEdge]bool, len(ideal.S))
	for _, segment := range ideal.S {
		used[segment] = true
	}
	retained := slices.Clone(best.layout.Lines)
	retained[edgeIndex] = Line{}
	shape := make(map[Point]gridroute.WireDirections)
	for i, line := range retained {
		for _, segment := range line.S {
			if used[segment] {
				retained[i] = Line{}
				break
			}
		}
		if len(retained[i].S) == 0 {
			continue
		}
		clear(shape)
		gridroute.LineDirections(grid.Path[Point, GridEdge](line), shape)
		for pt, mask := range shape {
			if other := points[pt]; other != 0 && !gridroute.IndependentCrossing(mask, other) {
				retained[i] = Line{}
				break
			}
		}
	}
	return retained
}

// Move an endpoint to expose a shorter route while
// staying within the existing canvas and respecting all dependencies.
func (p dagPlan) shiftDetourEndpoint(ctx context.Context, best dagCandidate, budget *searchBudget, edgeIndex, firstDetour int, id string) dagCandidate {
	if _, fixed := p.input.FixedPositions[id]; fixed {
		return best
	}
	rect := best.layout.Positions[id]
	width := best.layout.Widths[id]
	original := len(best.layout.Lines[edgeIndex].S)
	for _, delta := range []Point{{X: -1, Y: 0}, {X: 0, Y: -1}, {X: 0, Y: 1}, {X: -2, Y: 0}, {X: 0, Y: -2}, {X: 0, Y: 2}, {X: -3, Y: 0}, {X: -1, Y: -2}, {X: -1, Y: 2}, {X: -2, Y: -2}, {X: -2, Y: 2}, {X: 1, Y: 0}, {X: 2, Y: 0}, {X: 3, Y: 0}, {X: 0, Y: -3}, {X: 0, Y: 3}, {X: 0, Y: -4}, {X: 0, Y: 4}, {X: -3, Y: -1}, {X: -3, Y: 1}, {X: -4, Y: -2}, {X: -4, Y: 2}, {X: 1, Y: -2}, {X: 1, Y: 2}, {X: 2, Y: -2}, {X: 2, Y: 2}} {
		if !scan(budget, p.input) {
			break
		}
		moved := Point{X: rect.X + delta.X, Y: rect.Y + delta.Y}
		if !validPosition(moved, width, best.canvas) || moved.X+width > best.score.Columns ||
			!fitsPlacement(p.input, best.layout.Positions, best.layout.Widths, id, moved, width) {
			continue
		}
		positions := maps.Clone(best.layout.Positions)
		positions[id] = moved
		if !dagFlowsRight(p.input, Layout{Positions: positions, Widths: best.layout.Widths}) {
			continue
		}
		place := nodePlacement{positions: positions, widths: best.layout.Widths, right: best.score.Columns}
		orders := [][]int{{edgeIndex}, nil}
		if edgeIndex != firstDetour {
			orders = append(orders, []int{firstDetour, edgeIndex}, []int{edgeIndex, firstDetour})
		}
		for _, priority := range orders {
			result, ok := p.routeDAGWithPriority(ctx, best.canvas, place, budget, priority, nil)
			if !ok || len(result.Lines[edgeIndex].S) >= original {
				continue
			}
			candidate, err := p.validateCandidate(ctx, best.canvas, result)
			if err == nil && candidate.betterThan(best) {
				best = candidate
			}
		}
	}
	return best
}
