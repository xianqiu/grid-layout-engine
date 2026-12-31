package dag

import (
	"context"
	"maps"
	"slices"

	"grid-layout-engine/internal/grid"
)

// A fixed row and left-to-right order turns horizontal placement into
// difference constraints. Visiting columns in order computes the minimum
// coordinate allowed by predecessors and earlier rectangles.
func (p dagPlan) compactDAGPlacement(best dagCandidate, order []string, first int) map[string]Point {
	original := best.layout.Positions
	positions := maps.Clone(original)
	for i, id := range order {
		point := original[id]
		if point.X < first {
			continue
		}
		left := 0
		for _, index := range p.incoming[p.index[id]] {
			source := p.input.Edges[index].U
			left = max(left, positions[source].X+best.layout.Widths[source])
		}
		for _, prior := range order[:i] {
			position := positions[prior]
			if abs(position.Y-point.Y) <= p.input.RowGap {
				left = max(left, position.X+best.layout.Widths[prior]+p.input.ColumnGap)
			}
		}
		point.X = min(point.X, left)
		positions[id] = point
	}
	return positions
}

// Try successively larger right-edge neighborhoods. Preserve wires that
// avoid the moved rectangles and reroute only the affected connections.
func (p dagPlan) improveDAGCoordinates(ctx context.Context, best dagCandidate, budget *searchBudget) dagCandidate {
	if len(p.input.FixedPositions) != 0 || len(p.ranks) > 128 || len(p.input.Edges) > 256 {
		return best
	}
	for _, bands := range []int{1, 2, 4, 8} {
		if !scan(budget, p.input) {
			break
		}
		order := make([]string, 0, len(p.input.Nodes))
		for _, node := range p.input.Nodes {
			order = append(order, node.ID)
		}
		slices.SortStableFunc(order, func(a, b string) int {
			return best.layout.Positions[a].X - best.layout.Positions[b].X
		})
		first := best.score.Columns
		for i := len(order) - 1; i >= 0; i-- {
			x := best.layout.Positions[order[i]].X
			if x != first {
				if bands == 0 {
					break
				}
				first, bands = x, bands-1
			}
		}
		goal := p.compactDAGPlacement(best, order, first)
		for _, step := range []int{1, best.score.Columns} {
			moved := make(map[string]rectangle)
			positions := maps.Clone(best.layout.Positions)
			for _, id := range order {
				point := positions[id]
				point.X = max(goal[id].X, point.X-step)
				if point != positions[id] {
					positions[id] = point
					moved[id] = rectangle{point, best.layout.Widths[id]}
				}
			}
			if len(moved) == 0 {
				break
			}
			input := p.input
			input.Rows = best.canvas
			grid := Layout{Positions: positions, Widths: best.layout.Widths}
			if !dagFlowsRight(input, grid) || !validDAGRectangles(input, grid, budget) {
				continue
			}
			place := nodePlacement{positions: positions, widths: grid.Widths, right: best.score.Columns}
			retained := p.wiresOutsideMovedNodes(best.layout.Lines, moved)
			result, ok := p.repairDAGNeighborhood(ctx, best.canvas, place, budget, retained)
			if !ok {
				continue
			}
			candidate, err := p.validateCandidate(ctx, best.canvas, result)
			if err == nil && candidate.betterThan(best) {
				best = candidate
				break
			}
		}
	}
	return best
}

func validDAGRectangles(input Input, layout Layout, budget *searchBudget) bool {
	rows := make(map[int][]grid.Rectangle)
	for id, point := range layout.Positions {
		width := layout.Widths[id]
		if !validPosition(point, width, input.Rows) {
			return false
		}
		rows[point.Y] = append(rows[point.Y], grid.Rectangle{ID: id, Point: grid.Point(point), Width: width})
	}
	return grid.ValidateGaps(budget.Context, input.RowGap, input.ColumnGap, rows) == nil
}
