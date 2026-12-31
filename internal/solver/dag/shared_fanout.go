package dag

import (
	"context"
	"math"

	"grid-layout-engine/internal/limits"
)

// Route each hub's outgoing dependencies through a shared horizontal spine
// and a vertical feeder at the left of each leaf column.
func (p dagPlan) makeSharedFanout(ctx context.Context, rows int) (dagCandidate, error) {
	hubs, maxLeaves := p.fanoutChain()
	if maxLeaves < 8 || rows < 3 {
		return dagCandidate{}, ErrNoLayoutFound
	}
	// A wider requested canvas does not require a taller leaf block.
	center := min(rows, maxLeaves*2+4) / 2
	step := 1 + min(p.input.RowGap, rows-1)
	slots := make([]int, 0, maxLeaves)
	for y := center + 1; y < rows && len(slots) < maxLeaves; {
		slots = append(slots, y)
		if step >= rows-y {
			break
		}
		y += step
	}
	for y := center - 2; y >= 0 && len(slots) < maxLeaves; y -= step {
		slots = append(slots, y)
	}
	if len(slots) == 0 {
		return dagCandidate{}, ErrNoLayoutFound
	}
	place := nodePlacement{positions: make(map[string]Point, len(p.ranks)), widths: p.widths}
	lines := make([]Line, len(p.input.Edges))
	remaining, x := limits.GridEdges, 0
	gap := max(p.input.ColumnGap, 2)
	for _, hub := range hubs {
		if err := ctx.Err(); err != nil {
			return dagCandidate{}, err
		}
		node := p.input.Nodes[hub]
		width := p.widths[node.ID]
		if width > math.MaxInt-x {
			return dagCandidate{}, ErrResourceLimit
		}
		place.positions[node.ID] = Point{X: x, Y: center}
		source := Point{X: x + width, Y: center}
		right := source.X
		var leaves []int
		for _, i := range p.outgoing[hub] {
			if len(p.outgoing[p.index[p.input.Edges[i].V]]) == 0 {
				leaves = append(leaves, i)
			}
		}
		for start := 0; start < len(leaves); {
			end := start + min(len(leaves)-start, len(slots))
			if gap > math.MaxInt-right {
				return dagCandidate{}, ErrResourceLimit
			}
			column := right + gap
			feeder := column - 1
			for offset, i := range leaves[start:end] {
				id := p.input.Edges[i].V
				if p.widths[id] > math.MaxInt-column {
					return dagCandidate{}, ErrResourceLimit
				}
				target := Point{X: column, Y: slots[offset]}
				place.positions[id] = target
				right = max(right, column+p.widths[id])
				line := Line{A: source, B: target}
				if !appendDAGSegment(&line, source, Point{X: feeder, Y: center}, &remaining) ||
					!appendDAGSegment(&line, Point{X: feeder, Y: center}, Point{X: feeder, Y: target.Y}, &remaining) ||
					!appendDAGSegment(&line, Point{X: feeder, Y: target.Y}, target, &remaining) {
					return dagCandidate{}, ErrResourceLimit
				}
				lines[i] = line
			}
			start = end
		}
		if gap > math.MaxInt-right {
			return dagCandidate{}, ErrResourceLimit
		}
		x = right + gap
	}
	for i, edge := range p.input.Edges {
		if len(lines[i].S) != 0 {
			continue
		}
		from := place.positions[edge.U]
		line := Line{A: Point{X: from.X + p.widths[edge.U], Y: center}, B: place.positions[edge.V]}
		if !appendDAGSegment(&line, line.A, line.B, &remaining) {
			return dagCandidate{}, ErrResourceLimit
		}
		lines[i] = line
	}
	return p.validateCandidate(ctx, rows, place.withLines(lines))
}
