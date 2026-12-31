package gridroute

import (
	"context"
	"slices"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/limits"
)

type Failure[E comparable] struct {
	Edge      int
	Contested map[E]bool
}

// RouteFixed routes every edge at fixed node coordinates. The caller owns
// priorities, retained paths, retry policy, and the decision to share wires.
// The budget must be non-nil, and retained is empty or indexed by edge.
func RouteFixed[P grid.GridPoint, E grid.Segment[P], L grid.LineShape[P, E], N grid.NodeShape, A grid.EdgeShape](
	ctx context.Context, rows, right int, nodes []N, edges []A, positions map[string]P, widths map[string]int,
	budget *Budget, priority []int, retained []L, share bool, failure *Failure[E],
) ([]L, bool) {
	g := Router[P, E]{Rows: rows, Right: right, Budget: budget, SearchLimit: limits.PathStates,
		Workspace: &Workspace[P]{}, Used: make(map[E]bool)}
	ids := make([]string, len(nodes))
	for i, node := range nodes {
		ids[i] = grid.Node(node).ID
	}
	index := g.AddNodes(ids, positions, widths)
	occupied := make(map[P]WireDirections)
	branchStarts := make(map[P]bool)
	sourcePoints := make(map[P]WireDirections)
	branching := false
	g.AllowStep = func(from, to P, in, out int) bool {
		if branching {
			if sourcePoints[to] != 0 {
				return false
			}
			if in < 0 && branchStarts[from] {
				return true
			}
		}
		return CanPassWire(occupied[from], in, out)
	}
	order := make([]int, 0, len(edges))
	distances := make([]int, len(edges))
	for i, edge := range edges {
		e := grid.Edge(edge)
		if len(retained) != 0 && len(grid.Path[P, E](retained[i]).S) != 0 {
			continue
		}
		order = append(order, i)
		distances[i] = grid.Point(positions[e.V]).X - grid.Point(positions[e.U]).X
	}
	var ranks []int
	if len(priority) > 0 {
		ranks = make([]int, len(edges))
		for rank, edge := range priority {
			if edge >= 0 && edge < len(ranks) && ranks[edge] == 0 {
				ranks[edge] = len(priority) - rank
			}
		}
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if ranks != nil && ranks[a] != ranks[b] {
			return ranks[b] - ranks[a]
		}
		return distances[a] - distances[b]
	})
	lines := make([]L, len(edges))
	bySource := make(map[string][]int)
	points := make(map[P]WireDirections)
	segments := 0
	reserve := func(line grid.Path[P, E]) {
		segments += len(line.S)
		for _, segment := range line.S {
			g.Used[segment] = true
		}
		clear(points)
		LineDirections(line, points)
		for point, mask := range points {
			occupied[point] |= mask
		}
	}
	for i, value := range retained {
		line := grid.Path[P, E](value)
		if len(line.S) > 0 {
			lines[i] = L(line)
			reserve(line)
			if share {
				source := grid.Edge(edges[i]).U
				bySource[source] = append(bySource[source], i)
			}
		}
	}
	prefixes := make(map[P]routePrefix[P, E])
	adjacent := make(map[P]branchNeighbors[P])
	var starts []P
	for _, i := range order {
		if budget.exhausted() || ctx.Err() != nil {
			return nil, false
		}
		e := grid.Edge(edges[i])
		u, v := index[e.U], index[e.V]
		var line grid.Path[P, E]
		var ok bool
		if share && len(bySource[e.U]) != 0 {
			clear(sourcePoints)
			clear(prefixes)
			starts = starts[:0]
			for _, previous := range bySource[e.U] {
				prior := grid.Path[P, E](lines[previous])
				if !budget.spend(len(prior.S)) {
					return nil, false
				}
				LineDirections(prior, sourcePoints)
				starts = appendBranchStarts(prior, prefixes, adjacent, starts)
			}
			// A branch must not turn an independent crossing into a junction.
			clear(branchStarts)
			starts = slices.DeleteFunc(starts, func(at P) bool {
				if sourcePoints[at] != occupied[at] || !g.Clear(at, -1) {
					return true
				}
				branchStarts[at] = true
				return false
			})
			branching = true
			line, ok = g.Route(starts, g.Ports(v), u, v)
			branching = false
			if ok {
				prefix := prefixes[line.A]
				if !budget.fitsOutput(segments, len(line.S)+len(prefix.edges)) {
					return nil, false
				}
				line.A = prefix.port
				line.S = append(line.S, prefix.edges...)
			}
		}
		if !ok {
			line, ok = g.straightRight(u, v)
		}
		if !ok {
			if failure != nil && failure.Contested != nil {
				clear(failure.Contested)
				g.trace = failure.Contested
			}
			line, ok = g.Route(g.Ports(u), g.Ports(v), u, v)
			g.trace = nil
		}
		if !ok {
			if failure != nil {
				failure.Edge = i
			}
			return nil, false
		}
		if !budget.fitsOutput(segments, len(line.S)) {
			return nil, false
		}
		lines[i] = L(line)
		reserve(line)
		if share {
			bySource[e.U] = append(bySource[e.U], i)
		}
	}
	return lines, true
}

type routePrefix[P grid.GridPoint, E grid.Segment[P]] struct {
	port  P
	edges []E
}

type branchNeighbors[P grid.GridPoint] struct {
	points [2]P
	degree int
}

func appendBranchStarts[P grid.GridPoint, E grid.Segment[P]](
	line grid.Path[P, E], prefixes map[P]routePrefix[P, E], adjacent map[P]branchNeighbors[P], starts []P,
) []P {
	// Search paths store unordered segments. Walk them from the source
	// once so every branch point can refer to a complete source prefix.
	clear(adjacent)
	add := func(from, to P) bool {
		neighbors := adjacent[from]
		if neighbors.degree == len(neighbors.points) {
			return false
		}
		neighbors.points[neighbors.degree] = to
		neighbors.degree++
		adjacent[from] = neighbors
		return true
	}
	for _, edge := range line.S {
		a, b := edge[0], edge[1]
		if !add(a, b) || !add(b, a) {
			return starts
		}
	}
	for point, neighbors := range adjacent {
		degree := 2
		if point == line.A || point == line.B {
			degree = 1
		}
		if neighbors.degree != degree {
			return starts
		}
	}
	if adjacent[line.A].degree != 1 || adjacent[line.B].degree != 1 {
		return starts
	}
	edges := make([]E, 0, len(line.S))
	from, to := line.A, adjacent[line.A].points[0]
	for to != line.B {
		edges = append(edges, grid.OrderedSegment[P, E](from, to))
		if _, exists := prefixes[to]; !exists {
			prefixes[to] = routePrefix[P, E]{line.A, edges}
			starts = append(starts, to)
		}
		neighbors := adjacent[to].points
		from, to = to, nextPoint(neighbors[:], from)
	}
	return starts
}

func (g Router[P, E]) straightRight(u, v int) (grid.Path[P, E], bool) {
	source, target := g.Nodes[u], g.Nodes[v]
	left, right := source.X+source.Width, target.X
	length := right - left
	if length < 1 || !g.Budget.fitsOutput(len(g.Used), length) {
		return grid.Path[P, E]{}, false
	}
	for _, row := range [2]int{source.Y, source.Y + 1} {
		if row < target.Y || row > target.Y+1 {
			continue
		}
		a, b := P(grid.Point{X: left, Y: row}), P(grid.Point{X: right, Y: row})
		if !g.Clear(a, u) || !g.Clear(b, v) || length > g.Budget.Remaining {
			continue
		}
		ok := true
		for x := left; x < right; x++ {
			p, q := P(grid.Point{X: x, Y: row}), P(grid.Point{X: x + 1, Y: row})
			if (x-left)%256 == 0 && g.Budget.canceled() {
				return grid.Path[P, E]{}, false
			}
			if !g.AllowStep(p, q, 0, 0) || g.Used[E{p, q}] || q != b && !g.Clear(q, -1) {
				g.Budget.spend(x - left + 1)
				ok = false
				break
			}
		}
		if ok {
			g.Budget.spend(length)
			line := grid.Path[P, E]{A: a, B: b, S: make([]E, 0, length)}
			for x := left; x < right; x++ {
				line.S = append(line.S, E{P(grid.Point{X: x, Y: row}), P(grid.Point{X: x + 1, Y: row})})
			}
			return line, true
		}
	}
	return grid.Path[P, E]{}, false
}

type WireDirections uint8

const (
	wireLeft WireDirections = 1 << iota
	wireRight
	wireUp
	wireDown
	Horizontal = wireLeft | wireRight
	Vertical   = wireUp | wireDown
)

var DirectionMasks = [...]WireDirections{wireRight, wireUp, wireDown, wireLeft}

func WireDirection(a, b grid.Point) WireDirections {
	switch {
	case a.X < b.X:
		return wireRight
	case a.X > b.X:
		return wireLeft
	case a.Y < b.Y:
		return wireDown
	default:
		return wireUp
	}
}

func LineDirections[P grid.GridPoint, E grid.Segment[P]](line grid.Path[P, E], points map[P]WireDirections) {
	for _, segment := range line.S {
		a, b := segment[0], segment[1]
		points[a] |= WireDirection(grid.Point(a), grid.Point(b))
		points[b] |= WireDirection(grid.Point(b), grid.Point(a))
	}
	delete(points, line.A)
	delete(points, line.B)
}

func nextPoint[P comparable](neighbors []P, previous P) P {
	if neighbors[0] == previous {
		return neighbors[1]
	}
	return neighbors[0]
}

// RetryFixed retries a placement, prioritizing the edge that blocked each pass.
func RetryFixed[P grid.GridPoint, E grid.Segment[P], L grid.LineShape[P, E], N grid.NodeShape, A grid.EdgeShape](
	ctx context.Context, rows, right int, nodes []N, edges []A, positions map[string]P, widths map[string]int,
	budget *Budget, retained []L, share bool, attempts int,
) ([]L, bool) {
	var priority []int
	for range attempts {
		failure := Failure[E]{Edge: -1}
		lines, ok := RouteFixed(ctx, rows, right, nodes, edges, positions, widths, budget, priority, retained, share, &failure)
		if ok || failure.Edge < 0 || slices.Contains(priority, failure.Edge) || budget.exhausted() {
			return lines, ok
		}
		priority = append([]int{failure.Edge}, priority...)
	}
	return nil, false
}
