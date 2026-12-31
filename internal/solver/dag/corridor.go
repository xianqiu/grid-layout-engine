package dag

import (
	"context"
	"math"

	"grid-layout-engine/internal/limits"
)

// makeCorridor gives each terminal a unique column and colors overlapping
// horizontal intervals. This trades columns for a bounded number of rows
// without searching paths or introducing bends at intermediate layers.
func (p dagPlan) makeCorridor(ctx context.Context, order []int, split bool) (dagCandidate, error) {
	if len(p.input.FixedPositions) != 0 {
		return dagCandidate{}, ErrNoLayoutFound
	}
	place := nodePlacement{positions: make(map[string]Point, len(order)), widths: make(map[string]int, len(order))}
	lines := make([]Line, len(p.input.Edges))
	right := 0
	gap := max(1, p.input.ColumnGap)
	for _, n := range order {
		if err := ctx.Err(); err != nil {
			return dagCandidate{}, err
		}
		node := p.input.Nodes[n]
		ports := len(p.incoming[n]) + len(p.outgoing[n])
		width := max(p.widths[node.ID], ports-1)
		if node.Width > 0 && width > node.Width {
			return dagCandidate{}, ErrNoLayoutFound
		}
		if right != 0 {
			if right > math.MaxInt-gap {
				return dagCandidate{}, ErrResourceLimit
			}
			right += gap
		}
		if width > math.MaxInt-right {
			return dagCandidate{}, ErrResourceLimit
		}
		place.positions[node.ID] = Point{X: right}
		place.widths[node.ID] = width
		for i, edge := range p.incoming[n] {
			lines[edge].B = Point{X: right + i, Y: 1}
		}
		for i, edge := range p.outgoing[n] {
			lines[edge].A = Point{X: right + width - i, Y: 1}
		}
		right += width
	}
	intervals := make([]dagSection, len(lines))
	for i, line := range lines {
		intervals[i] = dagSection{edge: i, low: line.A.X, high: line.B.X}
	}
	tracks := assignDAGTracks(intervals)
	height := max(1, tracks+1)
	if split {
		// Reserve one node band on either side of the routing tracks.
		// Alternate the topological order to distribute parallel branches.
		height += 2
		tuckNodes := len(order) <= 200_000/max(1, len(intervals))
		for slot, n := range order {
			id := p.input.Nodes[n].ID
			pos := place.positions[id]
			first, last := 2, tracks+1
			if tuckNodes {
				first, last = tracks+1, 2
				for _, section := range intervals {
					if section.high >= pos.X && section.low <= pos.X+place.widths[id] {
						first = min(first, section.track+1)
						last = max(last, section.track+1)
					}
				}
			}
			// Move toward the center until the first horizontal track
			// crossing this node's column interval blocks further motion.
			pos.Y = first - 2
			portRow := first - 1
			if slot%2 != 0 {
				pos.Y = last + 1
				portRow = pos.Y
			}
			place.positions[id] = pos
			for _, i := range p.incoming[n] {
				lines[i].B.Y = portRow
			}
			for _, i := range p.outgoing[n] {
				lines[i].A.Y = portRow
			}
		}
	}
	remaining := limits.GridEdges
	for _, section := range intervals {
		if err := ctx.Err(); err != nil {
			return dagCandidate{}, err
		}
		line := &lines[section.edge]
		left := Point{X: line.A.X, Y: section.track + 1}
		right := Point{X: line.B.X, Y: left.Y}
		length := section.high - section.low
		vertical := abs(line.A.Y-left.Y) + abs(line.B.Y-right.Y)
		if length > remaining || vertical > remaining-length {
			return dagCandidate{}, ErrResourceLimit
		}
		line.S = make([]GridEdge, 0, length+vertical)
		if !appendDAGSegment(line, line.A, left, &remaining) ||
			!appendDAGSegment(line, left, right, &remaining) ||
			!appendDAGSegment(line, right, line.B, &remaining) {
			return dagCandidate{}, ErrResourceLimit
		}
	}
	return p.validateCandidate(ctx, height, place.withLines(lines))
}
