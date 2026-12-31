// Package directedcycle lays out directed graphs that may contain cycles.
package directedcycle

import (
	"context"
	"fmt"
	"slices"

	"grid-layout-engine/internal/graph"
	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
)

type (
	Input    = grid.Input
	Layout   = grid.Layout
	Point    = grid.Point
	Node     = grid.Node
	Line     = grid.Line
	GridEdge = grid.GridEdge
)

type Result struct {
	Layout
	Rows, Columns int
	Groups        []CycleGroup
}

func (p plan) refine(ctx context.Context, result Result) (Result, error) {
	result, err := p.compactTracks(ctx, result)
	if err != nil {
		return result, err
	}
	return p.packCycleComponents(ctx, result)
}

func validateLayout(ctx context.Context, input Input, result Layout, rows int, share bool, widths map[string]int) (gridroute.Metrics, error) {
	input.Rows = rows
	measured, err := gridroute.ValidateLayout(ctx, input, result, widths, share)
	return measured.Metrics, err
}

func less(a, b gridroute.Metrics) bool {
	if a.Columns != b.Columns {
		return a.Columns < b.Columns
	}
	if a.Crossings != b.Crossings {
		return a.Crossings < b.Crossings
	}
	if a.Bends != b.Bends {
		return a.Bends < b.Bends
	}
	return a.GridEdges < b.GridEdges
}

func abs(n int) int { return max(n, -n) }

type CycleGroup = grid.CycleGroup

type plan struct {
	input        Input
	widths       map[string]int
	groups       [][]string
	groupOf      map[string]int
	cyclic       []bool
	order        []string
	compactOrder []string
	reverseOrder []string
	isolated     []string
	components   [][]string
}

func newPlan(ctx context.Context, input Input, widths map[string]int) (plan, error) {
	g := graph.Graph{Nodes: make([]string, len(input.Nodes)), Edges: make([]graph.Edge, len(input.Edges))}
	for i, node := range input.Nodes {
		g.Nodes[i] = node.ID
	}
	for i, edge := range input.Edges {
		g.Edges[i] = graph.Edge{From: edge.U, To: edge.V}
	}
	groups, err := graph.StronglyConnectedComponents(ctx, g)
	if err != nil {
		if ctx.Err() != nil {
			return plan{}, ctx.Err()
		}
		return plan{}, err
	}
	p := plan{input: input, widths: widths, groups: groups, groupOf: make(map[string]int, len(input.Nodes)), cyclic: make([]bool, len(groups))}
	for i, group := range groups {
		p.cyclic[i] = len(group) > 1
		for _, id := range group {
			p.groupOf[id] = i
		}
	}
	// Keep each weak component contiguous so independent edge intervals
	// can reuse the same routing tracks.
	neighbors := make([][]int, len(groups))
	incoming, outgoing := make([][]int, len(groups)), make([][]int, len(groups))
	seenArcs := make(map[[2]int]bool)
	incident := make([]bool, len(groups))
	for _, edge := range input.Edges {
		a, b := p.groupOf[edge.U], p.groupOf[edge.V]
		incident[a], incident[b] = true, true
		if arc := [2]int{a, b}; a != b && !seenArcs[arc] {
			seenArcs[arc] = true
			outgoing[a], incoming[b] = append(outgoing[a], b), append(incoming[b], a)
			neighbors[a] = append(neighbors[a], b)
			neighbors[b] = append(neighbors[b], a)
		}
		if edge.U == edge.V {
			p.cyclic[a] = true
		}
	}
	seen := make([]bool, len(groups))
	for _, node := range input.Nodes {
		i := p.groupOf[node.ID]
		if seen[i] {
			continue
		}
		seen[i] = true
		if !incident[i] {
			p.isolated = append(p.isolated, node.ID)
			continue
		}
		component := []int{i}
		for j := 0; j < len(component); j++ {
			for _, next := range neighbors[component[j]] {
				if !seen[next] {
					seen[next] = true
					component = append(component, next)
				}
			}
		}
		slices.Sort(component)
		var members []string
		for _, group := range component {
			members = append(members, groups[group]...)
		}
		p.components = append(p.components, members)
		p.order = append(p.order, members...)
		for _, group := range compactCycleOrder(component, incoming, outgoing) {
			p.compactOrder = append(p.compactOrder, groups[group]...)
		}
		reversed := compactCycleOrder(component, outgoing, incoming)
		slices.Reverse(reversed)
		for _, group := range reversed {
			p.reverseOrder = append(p.reverseOrder, groups[group]...)
		}
	}
	return p, nil
}

func (p plan) groupsFor(result Layout) []CycleGroup {
	groups := make([]CycleGroup, 0)
	for i, ids := range p.groups {
		if !p.cyclic[i] {
			continue
		}
		first := result.Positions[ids[0]]
		left, right, top, bottom := first.X, first.X, first.Y, first.Y+1
		for _, id := range ids {
			node := result.Positions[id]
			left, right = min(left, node.X), max(right, node.X+result.Widths[id])
			top, bottom = min(top, node.Y), max(bottom, node.Y+1)
		}
		groups = append(groups, CycleGroup{NodeIDs: ids, Column: left, Row: top, Width: right - left, Height: bottom - top})
	}
	return groups
}

// Select among currently available groups by how many predecessor trunks
// their placement can finish. Compare this order against the DFS order.
func compactCycleOrder(component []int, incoming, outgoing [][]int) []int {
	remainingIn, remainingOut := make(map[int]int, len(component)), make(map[int]int, len(component))
	var ready []int
	for _, group := range component {
		remainingIn[group], remainingOut[group] = len(incoming[group]), len(outgoing[group])
		if len(incoming[group]) == 0 {
			ready = append(ready, group)
		}
	}
	result := make([]int, 0, len(component))
	work := 256 * len(component)
	for len(ready) > 0 {
		chosen := 0
		best := -1
		for i, group := range ready {
			if work <= 0 {
				break
			}
			work -= 1 + len(incoming[group])
			score := 0
			for _, pred := range incoming[group] {
				if remainingOut[pred] == 1 {
					score++
				}
			}
			if score > best || score == best && len(outgoing[group]) < len(outgoing[ready[chosen]]) {
				best, chosen = score, i
			}
		}
		group := ready[chosen]
		ready[chosen] = ready[len(ready)-1]
		ready = ready[:len(ready)-1]
		result = append(result, group)
		for _, pred := range incoming[group] {
			remainingOut[pred]--
		}
		for _, child := range outgoing[group] {
			remainingIn[child]--
			if remainingIn[child] == 0 {
				ready = append(ready, child)
			}
		}
	}
	return result
}

func (p plan) validate(ctx context.Context, result Layout, rows, columns int) (gridroute.Metrics, error) {
	score, err := validateLayout(ctx, p.input, result, rows, true, p.widths)
	if err != nil {
		return gridroute.Metrics{}, err
	}
	left, right := make([]int, len(p.groups)), make([]int, len(p.groups))
	for i, group := range p.groups {
		left[i] = result.Positions[group[0]].X
		for _, id := range group {
			x := result.Positions[id].X
			left[i], right[i] = min(left[i], x), max(right[i], x+result.Widths[id])
		}
	}
	for _, edge := range p.input.Edges {
		u, v := p.groupOf[edge.U], p.groupOf[edge.V]
		if u != v && right[u] > left[v] {
			return gridroute.Metrics{}, fmt.Errorf("edge %s → %s goes against group order", edge.U, edge.V)
		}
	}
	if score.Columns != columns {
		return gridroute.Metrics{}, fmt.Errorf("directed-cycle view width %d differs from occupied columns %d", columns, score.Columns)
	}
	return score, nil
}
