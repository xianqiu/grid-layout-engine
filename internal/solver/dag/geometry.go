package dag

import (
	"grid-layout-engine/internal/grid"
)

func validPosition(p Point, width, rows int) bool { return grid.ValidPosition(p, width, rows) }

func gridEdge(a, b Point) GridEdge { return grid.OrderedSegment[Point, GridEdge](a, b) }
func scan(b *searchBudget, input Input) bool {
	return b.Spend(1) && b.Spend(len(input.Nodes)) && b.Spend(len(input.Edges))
}
func fitsPlacement(input Input, positions map[string]Point, widths map[string]int, id string, point Point, width int) bool {
	candidate := rectangle{point, width}
	for _, other := range input.Nodes {
		if other.ID != id &&
			conflicts(candidate, rectangle{positions[other.ID], widths[other.ID]}, input.ColumnGap, input.RowGap) {
			return false
		}
	}
	return true
}

type rectangle struct {
	Point
	width int
}

func (r rectangle) contains(p Point) bool {
	return p.X >= r.X && p.X <= r.X+r.width && p.Y >= r.Y && p.Y <= r.Y+1
}

func conflicts(a, b rectangle, columns, rows int) bool {
	return abs(a.Y-b.Y) <= rows && a.X-(b.X+b.width) < columns &&
		b.X-(a.X+a.width) < columns
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func dagFlowsRight(input Input, result Layout) bool {
	for _, edge := range input.Edges {
		if result.Positions[edge.U].X+result.Widths[edge.U] > result.Positions[edge.V].X {
			return false
		}
	}
	return true
}

// nodePlacement is the geometry shared by all routing strategies.
// The router treats both maps as read-only.
type nodePlacement struct {
	positions map[string]Point
	widths    map[string]int
	right     int
}

func (p nodePlacement) withLines(lines []Line) Layout {
	return Layout{Positions: p.positions, Widths: p.widths, Lines: lines}
}
