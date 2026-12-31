package dag

import (
	"context"
	"slices"

	"grid-layout-engine/internal/gridroute"
)

func (p dagPlan) routeCompact(ctx context.Context, rows int, place nodePlacement, budget *searchBudget) (Layout, bool) {
	return p.routeDAGWithPriority(ctx, rows, place, budget, nil, nil)
}

// Retry a failed placement by routing its blocking edges before short wires
// can occupy their ports or approach corridors.
func (p dagPlan) retryDAGRouting(ctx context.Context, rows int, place nodePlacement, budget *searchBudget) (Layout, bool) {

	lines, ok := gridroute.RetryFixed(ctx, rows, place.right, p.input.Nodes, p.input.Edges,
		place.positions, place.widths, budget, []Line(nil), true, 5)

	if !ok {
		return Layout{}, false
	}
	return place.withLines(lines), true
}

func (p dagPlan) routeDAGWithPriority(ctx context.Context, rows int, place nodePlacement, budget *searchBudget, priority []int, retained []Line) (Layout, bool) {
	return p.routeDAGAttempt(ctx, rows, place, budget, priority, retained, false, nil)
}

// Preserve routes with unchanged endpoints that do not touch any moved
// rectangle. Index rectangles by their two lattice rows for each wire scan.
func (p dagPlan) wiresOutsideMovedNodes(lines []Line, moved map[string]rectangle) []Line {
	byRow := make(map[int][]rectangle)
	for _, rect := range moved {
		byRow[rect.Y] = append(byRow[rect.Y], rect)
		byRow[rect.Y+1] = append(byRow[rect.Y+1], rect)
	}
	touches := func(point Point) bool {
		for _, rect := range byRow[point.Y] {
			if rect.contains(point) {
				return true
			}
		}
		return false
	}
	retained := slices.Clone(lines)
	for i, edge := range p.input.Edges {
		_, sourceMoved := moved[edge.U]
		_, targetMoved := moved[edge.V]
		if sourceMoved || targetMoved {
			retained[i] = Line{}
			continue
		}
		for _, segment := range lines[i].S {
			if touches(segment[0]) || touches(segment[1]) {
				retained[i] = Line{}
				break
			}
		}
	}
	return retained
}

type dagRouteFailure struct {
	edge      int
	contested map[GridEdge]bool
}

// Restart the changed neighborhood once with the failing edge first and
// release a bounded set of retained routes that compete for its grid edges.
func (p dagPlan) repairDAGNeighborhood(ctx context.Context, rows int, place nodePlacement, budget *searchBudget, retained []Line) (Layout, bool) {
	failure := dagRouteFailure{edge: -1, contested: make(map[GridEdge]bool)}
	result, ok := p.routeDAGAttempt(ctx, rows, place, budget, nil, retained, false, &failure)
	if ok || failure.edge < 0 || budget.Exhausted() {
		return result, ok
	}
	var reserved []int
	for i, line := range retained {
		if len(line.S) != 0 {
			reserved = append(reserved, i)
		}
	}
	blockers := gridroute.ConflictingRoutes[Point, GridEdge](retained, reserved, failure.contested)
	for _, i := range blockers[:min(3, len(blockers))] {
		retained[i] = Line{}
	}
	return p.routeDAGAttempt(ctx, rows, place, budget, []int{failure.edge}, retained, true, nil)
}

func (p dagPlan) routeDAGAttempt(ctx context.Context, rows int, place nodePlacement, budget *searchBudget, priority []int, retained []Line, share bool, failure *dagRouteFailure) (Layout, bool) {

	var report *gridroute.Failure[GridEdge]
	if failure != nil {
		report = &gridroute.Failure[GridEdge]{Edge: failure.edge, Contested: failure.contested}
	}
	lines, ok := gridroute.RouteFixed(ctx, rows, place.right, p.input.Nodes, p.input.Edges,
		place.positions, place.widths, budget, priority, retained, share, report)

	if failure != nil {
		failure.edge = report.Edge
	}
	if !ok {
		return Layout{}, false
	}
	return place.withLines(lines), true
}

func appendDAGSegment(line *Line, a, b Point, remaining *int) bool {
	length := abs(a.X - b.X)
	dx, dy := 0, 0
	switch {
	case a.X < b.X:
		dx = 1
	case a.X > b.X:
		dx = -1
	case a.Y < b.Y:
		dy = 1
		length = b.Y - a.Y
	case a.Y > b.Y:
		dy = -1
		length = a.Y - b.Y
	}
	if length > *remaining || a.X != b.X && a.Y != b.Y {
		return false
	}
	*remaining -= length
	for a != b {
		q := Point{X: a.X + dx, Y: a.Y + dy}
		line.S = append(line.S, gridEdge(a, q))
		a = q
	}
	return true
}
