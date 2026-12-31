package gridroute

import (
	"slices"
	"sort"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/limits"
)

type NodeRectangle struct {
	grid.Point
	Width int
}

func (r NodeRectangle) contains(p grid.Point) bool {
	return p.X >= r.X && p.X <= r.X+r.Width && p.Y >= r.Y && p.Y <= r.Y+1
}

// Router indexes fixed node rectangles and routes paths with caller-supplied reservations.
type Router[P grid.GridPoint, E grid.Segment[P]] struct {
	Budget      *Budget
	Workspace   *Workspace[P]
	trace       map[E]bool
	Rows, Right int
	SearchLimit int
	Nodes       []NodeRectangle
	NodesByRow  map[int][]int
	Used        map[E]bool
	AllowStep   func(P, P, int, int) bool
}

func (g Router[P, E]) Within(at P) bool {
	p := grid.Point(at)
	return p.X >= 0 && p.X <= g.Right && p.Y >= 0 && p.Y <= g.Rows
}

// A point belonging to more than one node cannot be used as a port by
// a nonempty line, since it would touch the other node as well.
func (g Router[P, E]) Clear(at P, selected int) bool {
	p := grid.Point(at)
	for _, row := range [2]int{p.Y, p.Y - 1} {
		ids := g.NodesByRow[row]
		next := sort.Search(len(ids), func(i int) bool { return g.Nodes[ids[i]].X > p.X })
		// On one row only neighboring rectangles can touch.
		for i := next - 1; i >= 0; i-- {
			id := ids[i]
			r := g.Nodes[id]
			if r.X+r.Width < p.X {
				break
			}
			if id != selected {
				return false
			}
		}
	}
	return true
}

func (g Router[P, E]) Ports(node int) []P {
	r := g.Nodes[node]
	var result []P
	// Include both corners and sample the interior for very wide nodes.
	stride := max(1, r.Width/128)
	for offset := 0; ; offset += min(stride, r.Width-offset) {
		for _, y := range []int{r.Y, r.Y + 1} {
			p := grid.Point{X: r.X + offset, Y: y}
			if !g.Clear(P(p), node) {
				continue
			}
			for _, d := range directions {
				q := grid.Point{X: p.X + d.X, Y: p.Y + d.Y}
				if g.Within(P(q)) && !r.contains(q) && !g.Used[grid.OrderedSegment[P, E](P(p), P(q))] {
					result = append(result, P(p))
					break
				}
			}
		}
		if offset == r.Width {
			break
		}
	}
	return result
}

func (g *Router[P, E]) AddNodes(ids []string, positions map[string]P, widths map[string]int) map[string]int {
	index := make(map[string]int, len(ids))
	g.NodesByRow = make(map[int][]int)
	for _, name := range ids {
		id, p := len(g.Nodes), grid.Point(positions[name])
		index[name] = id
		g.NodesByRow[p.Y] = append(g.NodesByRow[p.Y], id)
		g.Nodes = append(g.Nodes, NodeRectangle{p, widths[name]})
	}
	for _, ids := range g.NodesByRow {
		sort.Slice(ids, func(i, j int) bool { return g.Nodes[ids[i]].X < g.Nodes[ids[j]].X })
	}
	return index
}

func (g Router[P, E]) Route(starts, ends []P, u, v int) (grid.Path[P, E], bool) {
	if g.Budget.exhausted() || len(starts) == 0 || len(ends) == 0 {
		return grid.Path[P, E]{}, false
	}
	limit := g.SearchLimit
	if g.Budget != nil {
		limit = min(limit, g.Budget.Remaining)
	}
	result := Search[P, E](g.Workspace, starts, ends, Options[P]{
		StateLimit: limit,
		Canceled:   g.Budget.canceled,
		AcceptLength: func(length int) bool {
			return g.Budget.fitsOutput(len(g.Used), length)
		},
		AllowStep: func(from, to P, previous, next int, target bool) bool {
			if !g.Within(to) || g.AllowStep != nil && !g.AllowStep(from, to, previous, next) {
				return false
			}
			segment := grid.OrderedSegment[P, E](from, to)
			if g.Used[segment] {
				if g.trace != nil && (previous >= 0 || !g.Nodes[u].contains(grid.Point(to))) &&
					(g.Clear(to, -1) || target && g.Clear(to, v)) {
					g.trace[segment] = true
				}
				return false
			}
			if previous < 0 && g.Nodes[u].contains(grid.Point(to)) {
				return false
			}
			selected := -1
			if target {
				selected = v
			}
			return g.Clear(to, selected)
		},
	})
	g.Budget.spend(result.Visited)
	if result.Status == Found {
		return grid.Path[P, E]{A: result.Start, B: result.End, S: result.Segments}, true
	}
	if result.Status == StateLimit && g.Budget != nil {
		g.Budget.LimitReached = true
	}
	return grid.Path[P, E]{}, false
}

// ObstaclePath routes one edge around nodes with no previously reserved wires.
// A nonnegative portRow selects the destination cap by its row offset.
func ObstaclePath[P grid.GridPoint, E grid.Segment[P], N grid.NodeShape](rows, right int, nodes []N, positions map[string]P, widths map[string]int,
	budget *Budget, source, target string, portRow int,
) (grid.Path[P, E], bool) {
	g := Router[P, E]{Rows: rows, Right: right, Budget: budget, SearchLimit: limits.PathStates}
	ids := make([]string, len(nodes))
	for i, node := range nodes {
		ids[i] = grid.Node(node).ID
	}
	index := g.AddNodes(ids, positions, widths)
	u, v := index[source], index[target]
	ends := g.Ports(v)
	if portRow >= 0 {
		ends = slices.DeleteFunc(ends, func(at P) bool { return grid.Point(at).Y != g.Nodes[v].Y+portRow })
	}
	return g.Route(g.Ports(u), ends, u, v)
}
