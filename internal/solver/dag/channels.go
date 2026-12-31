package dag

import (
	"container/heap"
	"context"
	"maps"
	"math"
	"slices"

	"grid-layout-engine/internal/limits"
)

type dagTerminal struct {
	x, row int
}

type dagSection struct {
	edge, low, high, track int
}

type dagTrackEnds []dagSection

func (h dagTrackEnds) Len() int { return len(h) }
func (h dagTrackEnds) Less(i, j int) bool {
	return h[i].high < h[j].high || h[i].high == h[j].high && h[i].track < h[j].track
}
func (h dagTrackEnds) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *dagTrackEnds) Push(x any)   { *h = append(*h, x.(dagSection)) }
func (h *dagTrackEnds) Pop() any     { last := len(*h) - 1; x := (*h)[last]; *h = (*h)[:last]; return x }

// Color closed vertical intervals. Two wires can use the same column once
// the lower endpoint of the first precedes the upper endpoint of the next.
func assignDAGTracks(sections []dagSection) int {
	slices.SortStableFunc(sections, func(a, b dagSection) int { return a.low - b.low })
	ends := dagTrackEnds{}
	tracks := 0
	for i := range sections {
		section := &sections[i]
		if len(ends) != 0 && ends[0].high < section.low {
			section.track = ends[0].track
			ends[0] = *section
			heap.Fix(&ends, 0)
		} else {
			tracks++
			section.track = tracks
			heap.Push(&ends, *section)
		}
	}
	return tracks
}

func (p dagPlan) channelWidths() map[string]int {
	widths := maps.Clone(p.widths)
	for i, node := range p.input.Nodes {
		if node.Width == 0 {
			widths[node.ID] = max(widths[node.ID], len(p.incoming[i])-1, len(p.outgoing[i])-1)
		}
	}
	return widths
}

// makeChannels constructs a route using distinct terminal rows in each
// layer and dedicated vertical tracks between layers. A long edge receives
// a horizontal terminal in each intermediate layer.
func (p dagPlan) makeChannels(ctx context.Context, layers [][]int) (dagCandidate, error) {
	if len(p.input.FixedPositions) != 0 {
		return dagCandidate{}, ErrNoLayoutFound
	}
	p.orderLayers(layers)
	ranks := make([]int, len(p.ranks))
	for rank, layer := range layers {
		for _, node := range layer {
			ranks[node] = rank
		}
	}
	widths := p.channelWidths()
	placement := nodePlacement{positions: make(map[string]Point, len(p.ranks)), widths: widths}
	type edgeTerminals struct {
		first int
		lanes []dagTerminal
	}
	terminals := make([]edgeTerminals, len(p.input.Edges))
	boundaries := make([][]dagSection, len(layers)-1)
	through := make([][]int, len(layers))
	remaining := limits.GridEdges
	for i, e := range p.input.Edges {
		a, b := ranks[p.index[e.U]], ranks[p.index[e.V]]
		if b-a > remaining {
			return dagCandidate{}, ErrResourceLimit
		}
		remaining -= b - a
		terminals[i] = edgeTerminals{first: a, lanes: make([]dagTerminal, b-a+1)}
		for r := a + 1; r < b; r++ {
			through[r] = append(through[r], i)
		}
	}
	layerWidth := make([]int, len(layers))
	height := 1
	for r, layer := range layers {
		if err := ctx.Err(); err != nil {
			return dagCandidate{}, err
		}
		row := r % 2
		lane := func() int { y := row; row += 2; return y }
		lastNode := -1
		for _, n := range layer {
			id := p.input.Nodes[n].ID
			w := widths[id]
			layerWidth[r] = max(layerWidth[r], w)
			in, out := p.incoming[n], p.outgoing[n]
			if len(in)-1 > w || len(out)-1 > w {
				return dagCandidate{}, ErrNoLayoutFound
			}
			if row > math.MaxInt-4-2*len(in) {
				return dagCandidate{}, ErrResourceLimit
			}
			// Reserve a corner port in each direction at the node's row.
			// Additional paths fan above (incoming) and below (outgoing).
			for i, e := range in {
				if i == len(in)-1 {
					break
				}
				t := &terminals[e]
				t.lanes[r-t.first] = dagTerminal{len(in) - 2 - i, lane()}
			}
			y := row
			if lastNode >= 0 && y-lastNode <= p.input.RowGap {
				if p.input.RowGap >= math.MaxInt-lastNode-1 {
					return dagCandidate{}, ErrResourceLimit
				}
				y = lastNode + p.input.RowGap + 1
			}
			if y > math.MaxInt-4-2*len(out) {
				return dagCandidate{}, ErrResourceLimit
			}
			y += (r%2 - y%2 + 2) % 2
			placement.positions[id] = Point{Y: y}
			lastNode = y
			row = y + 2
			if len(in) != 0 {
				t := &terminals[in[len(in)-1]]
				t.lanes[r-t.first] = dagTerminal{0, y}
			}
			if len(out) != 0 {
				terminals[out[0]].lanes[0] = dagTerminal{w, y}
				for i, e := range out[1:] {
					terminals[e].lanes[0] = dagTerminal{w - i, lane()}
				}
			}
			height = max(height, y+1, row-2)
		}
		if len(through[r]) > (math.MaxInt-row)/2 {
			return dagCandidate{}, ErrResourceLimit
		}
		for _, e := range through[r] {
			t := &terminals[e]
			t.lanes[r-t.first] = dagTerminal{0, lane()}
			height = max(height, row-2)
		}
	}
	for e, t := range terminals {
		for i := 0; i+1 < len(t.lanes); i++ {
			a, b := t.lanes[i].row, t.lanes[i+1].row
			r := t.first + i
			boundaries[r] = append(boundaries[r], dagSection{edge: e, low: min(a, b), high: max(a, b)})
		}
	}
	bases := make([]int, len(layers))
	// Reuse the limit for the output expansion below.
	remaining = limits.GridEdges
	for r, sections := range boundaries {
		count := assignDAGTracks(sections)
		gap := max(count+1, p.input.ColumnGap)
		if layerWidth[r] > math.MaxInt-bases[r] || gap > math.MaxInt-bases[r]-layerWidth[r] {
			return dagCandidate{}, ErrResourceLimit
		}
		bases[r+1] = bases[r] + layerWidth[r] + gap
	}
	if layerWidth[len(layers)-1] > math.MaxInt-bases[len(layers)-1] {
		return dagCandidate{}, ErrResourceLimit
	}
	for n, node := range p.input.Nodes {
		pos := placement.positions[node.ID]
		pos.X = bases[ranks[n]]
		placement.positions[node.ID] = pos
	}
	lines := make([]Line, len(p.input.Edges))
	lengths := make([]int, len(lines))
	for i, t := range terminals {
		e := p.input.Edges[i]
		start, finish := t.lanes[0], t.lanes[len(t.lanes)-1]
		a, b := placement.positions[e.U], placement.positions[e.V]
		line := &lines[i]
		if start.row > a.Y {
			a.Y++
		}
		line.A, line.B = Point{X: a.X + start.x, Y: a.Y}, Point{X: b.X + finish.x, Y: b.Y}
		add := func(length int) bool {
			if length > remaining {
				return false
			}
			remaining -= length
			lengths[i] += length
			return true
		}
		if !add(line.B.X-line.A.X) || !add(abs(start.row-line.A.Y)) || !add(abs(finish.row-line.B.Y)) {
			return dagCandidate{}, ErrResourceLimit
		}
		for j := 1; j < len(t.lanes); j++ {
			if !add(abs(t.lanes[j].row - t.lanes[j-1].row)) {
				return dagCandidate{}, ErrResourceLimit
			}
		}
	}
	remaining = limits.GridEdges
	for i, length := range lengths {
		lines[i].S = make([]GridEdge, 0, length)
	}

	for r, sections := range boundaries {
		if err := ctx.Err(); err != nil {
			return dagCandidate{}, err
		}
		for _, section := range sections {
			e := section.edge
			t := terminals[e]
			left, right := t.lanes[r-t.first], t.lanes[r-t.first+1]
			line := &lines[e]
			a, b := Point{X: bases[r] + left.x, Y: left.row}, Point{X: bases[r+1] + right.x, Y: right.row}
			if r == t.first && !appendDAGSegment(line, line.A, a, &remaining) {
				return dagCandidate{}, ErrResourceLimit
			}
			x := bases[r] + layerWidth[r] + section.track
			if !appendDAGSegment(line, a, Point{X: x, Y: a.Y}, &remaining) || !appendDAGSegment(line, Point{X: x, Y: a.Y}, Point{X: x, Y: b.Y}, &remaining) ||
				!appendDAGSegment(line, Point{X: x, Y: b.Y}, b, &remaining) {
				return dagCandidate{}, ErrResourceLimit
			}
			if r-t.first+2 == len(t.lanes) {
				if !appendDAGSegment(line, b, line.B, &remaining) {
					return dagCandidate{}, ErrResourceLimit
				}
			}
		}
	}
	return p.validateCandidate(ctx, height, placement.withLines(lines))
}
