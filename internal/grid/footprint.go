package grid

import "grid-layout-engine/internal/packing"

// Bounds includes the rectangles of the selected nodes and the selected paths.
func Bounds[P GridPoint, E ~[2]P](positions map[string]P, widths map[string]int, nodes []string, edges []int, localEdges bool, segments func(int) []E) (left, top, width, height int) {
	first := Point(positions[nodes[0]])
	left, right, top, bottom := first.X, first.X, first.Y, first.Y+1
	for _, id := range nodes {
		at := Point(positions[id])
		left, right = min(left, at.X), max(right, at.X+widths[id])
		top, bottom = min(top, at.Y), max(bottom, at.Y+1)
	}
	for j, i := range edges {
		if localEdges {
			i = j
		}
		for _, edge := range segments(i) {
			a, b := Point(edge[0]), Point(edge[1])
			left, right = min(left, a.X, b.X), max(right, a.X, b.X)
			top, bottom = min(top, a.Y, b.Y), max(bottom, a.Y, b.Y)
		}
	}
	return left, top, right - left, bottom - top
}

// RowEnvelope conservatively fills the span between the outermost occupied
// coordinates on each row of the block.
func RowEnvelope[P GridPoint, E ~[2]P](positions map[string]P, widths map[string]int, nodes []string, edges []int, localEdges bool, left, top, height int, segments func(int) []E) [][]packing.Span {
	rows := make([][]packing.Span, height+1)
	spans := make([]packing.Span, len(rows))
	mark := func(y, from, to int) {
		y -= top
		span := packing.Span{Left: from - left, Right: to - left}
		if len(rows[y]) == 0 {
			spans[y] = span
			rows[y] = spans[y : y+1 : y+1]
		} else {
			row := &rows[y][0]
			row.Left, row.Right = min(row.Left, span.Left), max(row.Right, span.Right)
		}
	}
	for _, id := range nodes {
		at := Point(positions[id])
		for y := at.Y; y <= at.Y+1; y++ {
			mark(y, at.X, at.X+widths[id])
		}
	}
	for j, i := range edges {
		if localEdges {
			i = j
		}
		for _, edge := range segments(i) {
			for _, at := range edge {
				point := Point(at)
				mark(point.Y, point.X, point.X)
			}
		}
	}
	return rows
}
