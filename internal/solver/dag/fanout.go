package dag

import (
	"context"
	"math"

	"grid-layout-engine/internal/limits"
)

// makeFanoutChain places the leaves of each successive hub in two staircases.
// The center row is reserved for edges between hubs.
func (p dagPlan) makeFanoutChain(ctx context.Context) (dagCandidate, error) {
	hubs, maxLeaves := p.fanoutChain()
	if maxLeaves < 8 {
		return dagCandidate{}, ErrNoLayoutFound
	}
	center, rows := (maxLeaves+2)/2, maxLeaves+2
	place := nodePlacement{positions: make(map[string]Point, len(p.ranks)), widths: make(map[string]int, len(p.ranks))}
	lines := make([]Line, len(p.input.Edges))
	gap := max(p.input.ColumnGap, 1)
	remaining := limits.GridEdges
	nextX := 0
	for _, hub := range hubs {
		if err := ctx.Err(); err != nil {
			return dagCandidate{}, err
		}
		var leaves []int
		leafWidth := 1
		for _, j := range p.outgoing[hub] {
			id := p.input.Edges[j].V
			if len(p.outgoing[p.index[id]]) == 0 {
				leaves = append(leaves, j)
				leafWidth = max(leafWidth, p.widths[id])
			}
		}
		above := min(len(leaves)/2, center-1)
		below := len(leaves) - above
		node := p.input.Nodes[hub]
		width := max(p.widths[node.ID], above-1, below-1)
		if node.Width > 0 && node.Width != width {
			return dagCandidate{}, ErrNoLayoutFound
		}
		if width > math.MaxInt-nextX {
			return dagCandidate{}, ErrResourceLimit
		}
		root := Point{X: nextX, Y: center}
		place.positions[node.ID], place.widths[node.ID] = root, width
		right := root.X + width
		blockEnd := right
		for i, j := range leaves {
			id := p.input.Edges[j].V
			k, y, portY := i, center-2-i, center-1-i
			source := Point{X: right - i, Y: center}
			if i >= above {
				k = i - above
				y = center + 1 + k
				portY = y
				source = Point{X: right - k, Y: center + 1}
			}
			if y < 0 || y >= rows {
				return dagCandidate{}, ErrNoLayoutFound
			}
			// Farther leaves start earlier so their wires clear the closer
			// leaves even when those rectangles occupy consecutive rows.
			offset := above - 1 - k
			if i >= above {
				offset = below - 1 - k
			}
			if leafWidth > math.MaxInt-gap || gap > math.MaxInt-right ||
				offset > (math.MaxInt-right-gap)/(leafWidth+gap) {
				return dagCandidate{}, ErrResourceLimit
			}
			x := right + gap + offset*(leafWidth+gap)
			w := p.widths[id]
			if w > math.MaxInt-x {
				return dagCandidate{}, ErrResourceLimit
			}
			place.positions[id], place.widths[id] = Point{X: x, Y: y}, w
			blockEnd = max(blockEnd, x+w)
			line := Line{A: source, B: Point{X: x, Y: portY}}
			turn := Point{X: source.X, Y: portY}
			if !appendDAGSegment(&line, source, turn, &remaining) || !appendDAGSegment(&line, turn, line.B, &remaining) {
				return dagCandidate{}, ErrResourceLimit
			}
			lines[j] = line
		}
		if gap > math.MaxInt-blockEnd {
			return dagCandidate{}, ErrResourceLimit
		}
		nextX = blockEnd + gap
	}
	for i, e := range p.input.Edges {
		if len(lines[i].S) != 0 {
			continue
		}
		a, b := place.positions[e.U], place.positions[e.V]
		line := Line{A: Point{X: a.X + place.widths[e.U], Y: center}, B: b}
		if !appendDAGSegment(&line, line.A, line.B, &remaining) {
			return dagCandidate{}, ErrResourceLimit
		}
		lines[i] = line
	}
	return p.validateCandidate(ctx, rows, place.withLines(lines))
}

func (p dagPlan) fanoutChain() ([]int, int) {
	if len(p.input.FixedPositions) != 0 {
		return nil, 0
	}
	var hubs []int
	maxLeaves := 0
	for i, outgoing := range p.outgoing {
		if len(p.incoming[i]) > 1 || i != 0 && len(p.incoming[i]) == 0 {
			return nil, 0
		}
		if len(outgoing) == 0 {
			continue
		}
		hubs = append(hubs, i)
		leaves, successors := 0, 0
		for _, j := range outgoing {
			if len(p.outgoing[p.index[p.input.Edges[j].V]]) == 0 {
				leaves++
			} else {
				successors++
			}
		}
		if successors > 1 {
			return nil, 0
		}
		maxLeaves = max(maxLeaves, leaves)
	}
	return hubs, maxLeaves
}
