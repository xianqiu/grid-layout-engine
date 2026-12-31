package gridroute

import (
	"container/heap"
	"context"
	"errors"
	"maps"
	"math"
	"slices"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/limits"
)

var (
	ErrTrackCapacity    = errors.New("track ports have insufficient capacity")
	ErrTrackOutputLimit = errors.New("track output exceeds resource limit")
)

// TrackPlan assigns wires to tracks above and below a band of ordered nodes.
type TrackPlan[A grid.EdgeShape] struct {
	order  []string
	edges  []A
	widths map[string]int
	wires  []trackWire
	band   int
	lanes  [2]int
}

func (p TrackPlan[A]) Rows() int { return p.lanes[0] + p.band + p.lanes[1] }

func (p TrackPlan[A]) Widths() map[string]int { return p.widths }

func abs(n int) int { return max(n, -n) }

type trackInterval struct {
	source, left, right int
	edges               []int
	demand              map[int]int
}

type trackSlot struct{ end, row int }
type trackHeap []trackSlot

func (t trackHeap) Len() int { return len(t) }
func (t trackHeap) Less(i, j int) bool {
	return t[i].end < t[j].end || t[i].end == t[j].end && t[i].row < t[j].row
}
func (t trackHeap) Swap(i, j int)   { t[i], t[j] = t[j], t[i] }
func (t *trackHeap) Push(value any) { *t = append(*t, value.(trackSlot)) }
func (t *trackHeap) Pop() any {
	last := len(*t) - 1
	value := (*t)[last]
	*t = (*t)[:last]
	return value
}

type trackWire struct{ side, row, sourceOffset, targetOffset int }

const directTrack = -1

type trackPort struct {
	edge, other int
	source      bool
}

// Pack horizontal spans into reusable tracks. Each node uses a distinct
// lattice port for each incident wire on either side of the node band.
func AssignTracks[N grid.NodeShape, A grid.EdgeShape](ctx context.Context, nodes []N, edges []A,
	order []string, widths map[string]int, band int, favorDirection, share bool,
) (TrackPlan[A], error) {
	index := make(map[string]int, len(order))
	for i, id := range order {
		index[id] = i
	}
	fixed := make(map[string]bool)
	for _, value := range nodes {
		node := grid.Node(value)
		fixed[node.ID] = node.Width > 0
	}
	intervals := make([]trackInterval, 0, len(edges))
	wires := make([]trackWire, len(edges))
	directSlots := make(map[[2]int]bool)
	buses := make(map[[2]int]int)
	for i, value := range edges {
		edge := grid.Edge(value)
		u, v := index[edge.U], index[edge.V]
		if abs(u-v) == 1 {
			// Only the two flanking nodes own ports in this gap, and
			// track feeders remain within their node's column span.
			from, to := BandRow(u, band), BandRow(v, band)
			for row := max(from, to); row <= min(from, to)+1; row++ {
				slot := [2]int{min(u, v), row}
				if !directSlots[slot] {
					directSlots[slot] = true
					wires[i] = trackWire{side: directTrack, row: row}
					break
				}
			}
			if wires[i].side == directTrack {
				continue
			}
		}
		direction := 0
		if u > v {
			direction = 1
		}
		key := [2]int{u, direction}
		at, exists := buses[key]
		if !share || u == v || !exists {
			at = len(intervals)
			intervals = append(intervals, trackInterval{source: u, left: u, right: u, demand: map[int]int{u: 1}})
			if share && u != v {
				buses[key] = at
			}
		}
		bus := &intervals[at]
		bus.left, bus.right = min(bus.left, v), max(bus.right, v)
		bus.edges = append(bus.edges, i)
		bus.demand[v]++
	}
	slices.SortStableFunc(intervals, func(a, b trackInterval) int {
		if a.left != b.left {
			return a.left - b.left
		}
		return b.right - a.right
	})

	ports := make([][2][]trackPort, len(order))
	var tracks [2]trackHeap
	for _, interval := range intervals {
		if err := ctx.Err(); err != nil {
			return TrackPlan[A]{}, err
		}
		preferred := 0
		if interval.left < interval.source {
			preferred = 1
		}
		side, best := -1, [3]int{math.MaxInt, math.MaxInt, math.MaxInt}
		for _, s := range [2]int{preferred, 1 - preferred} {
			growth := 0
			for node, extra := range interval.demand {
				id := order[node]
				width := max(widths[id], len(ports[node][0])-1, len(ports[node][1])-1)
				added := max(0, len(ports[node][s])+extra-1-width)
				if added > 0 && fixed[id] {
					growth = -1
					break
				}
				growth += added
			}
			if growth < 0 {
				continue
			}
			count := len(tracks[s])
			if count == 0 || tracks[s][0].end >= interval.left {
				count++
			}
			direction := 0
			if s != preferred {
				direction = 1
			}
			cost := [3]int{growth, count + len(tracks[1-s]), max(count, len(tracks[1-s]))}
			if favorDirection {
				cost[1], cost[2] = direction, cost[1]
			}
			if cost[0] < best[0] || cost[0] == best[0] &&
				(cost[1] < best[1] || cost[1] == best[1] && cost[2] < best[2]) {
				side, best = s, cost
			}
		}
		if side < 0 {
			return TrackPlan[A]{}, ErrTrackCapacity
		}
		row := len(tracks[side])
		if row != 0 && tracks[side][0].end < interval.left {
			row = heap.Pop(&tracks[side]).(trackSlot).row
		}
		heap.Push(&tracks[side], trackSlot{interval.right, row})
		u := interval.source
		other := interval.right
		if preferred == 1 {
			other = interval.left
		}
		ports[u][side] = append(ports[u][side], trackPort{interval.edges[0], other, true})
		for _, edge := range interval.edges {
			v := index[grid.Edge(edges[edge]).V]
			wires[edge] = trackWire{side: side, row: row}
			ports[v][side] = append(ports[v][side], trackPort{edge, u, false})
		}
	}

	widths = maps.Clone(widths)
	for i, id := range order {
		widths[id] = max(widths[id], len(ports[i][0])-1, len(ports[i][1])-1)
		for _, list := range ports[i] {
			slices.SortStableFunc(list, func(a, b trackPort) int { return a.other - b.other })
			for j, port := range list {
				offset := j
				if len(list) == 1 && port.other > i {
					offset = widths[id]
				} else if len(list) > 1 {
					offset = j * (widths[id] / (len(list) - 1))
				}
				wire := &wires[port.edge]
				if port.source {
					wire.sourceOffset = offset
				} else {
					wire.targetOffset = offset
				}
			}
		}
	}
	for _, interval := range intervals {
		offset := wires[interval.edges[0]].sourceOffset
		for _, edge := range interval.edges[1:] {
			wires[edge].sourceOffset = offset
		}
	}
	return TrackPlan[A]{order: order, edges: edges, widths: widths, wires: wires, band: band, lanes: [2]int{len(tracks[0]), len(tracks[1])}}, nil
}

// DrawTracks draws an allocated plan at the supplied height.
func DrawTracks[P grid.GridPoint, E grid.Segment[P], L grid.LineShape[P, E], A grid.EdgeShape](
	ctx context.Context, plan TrackPlan[A], rows, rowGap, columnGap int, isolated []string,
) (map[string]P, []L, int, error) {
	if rows < plan.Rows() {
		return nil, nil, 0, ErrTrackCapacity
	}
	widths, wires, band, tracks := plan.widths, plan.wires, plan.band, plan.lanes
	positions := make(map[string]P, len(widths))
	lines := make([]L, len(wires))
	bandTop := (rows-(tracks[0]+band+tracks[1]))/2 + tracks[0]
	gap := max(1, columnGap)
	right := 0
	addColumn := func(width int) (int, bool) {
		start := right
		if start != 0 {
			if gap > math.MaxInt-start {
				return 0, false
			}
			start += gap
		}
		if width > math.MaxInt-start {
			return 0, false
		}
		right = start + width
		return start, true
	}
	for i, id := range plan.order {
		x, ok := addColumn(widths[id])
		if !ok {
			return nil, nil, 0, ErrTrackOutputLimit
		}
		positions[id] = P(grid.Point{X: x, Y: bandTop + BandRow(i, band)})
	}
	// Pack unconnected nodes into vertical columns after the routed components.
	stride := min(rowGap, rows-1) + 1
	perColumn := 1 + (rows-1)/stride
	for start := 0; start < len(isolated); {
		n := min(perColumn, len(isolated)-start)
		column := isolated[start : start+n]
		width := 0
		for _, id := range column {
			width = max(width, widths[id])
		}
		x, ok := addColumn(width)
		if !ok {
			return nil, nil, 0, ErrTrackOutputLimit
		}
		top := (rows - 1 - (n-1)*stride) / 2
		for i, id := range column {
			positions[id] = P(grid.Point{X: x, Y: top + i*stride})
		}
		start += n
	}

	remaining := limits.GridEdges
	for i, wire := range wires {
		if err := ctx.Err(); err != nil {
			return nil, nil, 0, err
		}
		edge := grid.Edge(plan.edges[i])
		a, b := grid.Point(positions[edge.U]), grid.Point(positions[edge.V])
		if wire.side == directTrack {
			if a.X < b.X {
				a.X += widths[edge.U]
			} else {
				b.X += widths[edge.V]
			}
			a.Y, b.Y = bandTop+wire.row, bandTop+wire.row
			length := abs(a.X - b.X)
			if length > remaining {
				return nil, nil, 0, ErrTrackOutputLimit
			}
			remaining -= length
			line := grid.Path[P, E]{A: P(a), B: P(b), S: make([]E, 0, length)}
			line.S = AppendTrackRun[P, E](line.S, a, b)
			lines[i] = L(line)
			continue
		}
		a.X, b.X = a.X+wire.sourceOffset, b.X+wire.targetOffset
		y := bandTop - 1 - wire.row
		if wire.side == 1 {
			a.Y++
			b.Y++
			y = bandTop + band + 1 + wire.row
		}
		dx, first, last := abs(a.X-b.X), abs(a.Y-y), abs(b.Y-y)
		if dx > remaining || first > remaining-dx || last > remaining-dx-first {
			return nil, nil, 0, ErrTrackOutputLimit
		}
		length := dx + first + last
		remaining -= length
		line := grid.Path[P, E]{A: P(a), B: P(b), S: make([]E, 0, length)}
		line.S = AppendTrackRun[P, E](line.S, a, grid.Point{X: a.X, Y: y})
		line.S = AppendTrackRun[P, E](line.S, grid.Point{X: a.X, Y: y}, grid.Point{X: b.X, Y: y})
		line.S = AppendTrackRun[P, E](line.S, grid.Point{X: b.X, Y: y}, b)
		lines[i] = L(line)
	}
	return positions, lines, right, nil
}

// BandRow sweeps up and down within the central band.
func BandRow(index, band int) int {
	if band == 1 {
		return 0
	}
	step := index % (2 * (band - 1))
	return min(step, 2*(band-1)-step)
}

func AppendTrackRun[P grid.GridPoint, E grid.Segment[P]](segments []E, from, to grid.Point) []E {
	for from != to {
		next := from
		switch {
		case next.X < to.X:
			next.X++
		case next.X > to.X:
			next.X--
		case next.Y < to.Y:
			next.Y++
		default:
			next.Y--
		}
		segments = append(segments, grid.OrderedSegment[P, E](P(from), P(next)))
		from = next
	}
	return segments
}
