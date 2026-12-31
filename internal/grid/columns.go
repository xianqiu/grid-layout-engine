package grid

import (
	"maps"
	"slices"
	"sort"
)

// EmptyColumnCuts finds unit strips clear of nodes and vertical wires.
func EmptyColumnCuts[P GridPoint, E Segment[P], L LineShape[P, E]](positions map[string]P, widths map[string]int, lines []L, columns, columnGap int) []int {
	type span struct{ left, right int }
	bands := make([]span, 0, len(positions))
	for id, pos := range positions {
		bands = append(bands, span{Point(pos).X, Point(pos).X + widths[id]})
	}
	slices.SortFunc(bands, func(a, b span) int { return a.left - b.left })
	vertical := make([]bool, columns+1)
	for _, line := range lines {
		for _, edge := range Path[P, E](line).S {
			if Point(edge[0]).X == Point(edge[1]).X {
				vertical[Point(edge[0]).X] = true
			}
		}
	}
	var cuts []int
	right := 0
	for _, band := range bands {
		extra := band.left - right - max(1, columnGap)
		for x := right; x < band.left && extra > 0; x++ {
			if !vertical[x] && !vertical[x+1] {
				cuts = append(cuts, x)
				extra--
			}
		}
		right = max(right, band.right)
	}
	return cuts
}

// ContractColumns removes the specified unit strips in original column order.
func ContractColumns[P GridPoint, E Segment[P], L LineShape[P, E]](original map[string]P, lines []L, cuts []int) (map[string]P, []L) {
	positions := maps.Clone(original)
	shifted := make([]L, len(lines))
	move := func(at P) P {
		p := Point(at)
		p.X -= sort.SearchInts(cuts, p.X)
		return P(p)
	}
	for id, pos := range positions {
		positions[id] = move(pos)
	}
	for i, value := range lines {
		line := Path[P, E](value)
		next := Path[P, E]{A: move(line.A), B: move(line.B), S: make([]E, 0, len(line.S))}
		for _, edge := range line.S {
			a, b := move(edge[0]), move(edge[1])
			if a != b {
				next.S = append(next.S, E{a, b})
			}
		}
		shifted[i] = L(next)
	}
	return positions, shifted
}
