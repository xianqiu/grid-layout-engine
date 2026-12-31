package gridroute

import (
	"context"
	"fmt"

	"grid-layout-engine/internal/grid"
)

type Metrics struct{ Columns, Crossings, Bends, GridEdges int }

// Measurement includes the occupied row interval [Top, Bottom).
type Measurement struct {
	Metrics
	Top, Bottom int
}

// ValidateLayout verifies the candidate and measures both nodes and wires.
// minimums are prepared node width constraints, including solver-specific minima.
func ValidateLayout(ctx context.Context, input grid.Input, result grid.Layout, minimums map[string]int, shareSource bool) (Measurement, error) {
	if err := grid.ValidateGeometry(ctx, input, result, minimums, shareSource); err != nil {
		return Measurement{}, err
	}
	m := Measurement{Top: input.Rows}
	for id, pos := range result.Positions {
		m.Columns = max(m.Columns, pos.X+result.Widths[id])
		m.Top = min(m.Top, pos.Y)
		m.Bottom = max(m.Bottom, pos.Y+1)
	}
	if err := inspectWires(ctx, input.Edges, result.Lines, &m); err != nil {
		return Measurement{}, err
	}
	return m, nil
}

// Geometry validation guarantees simple paths with compatible segment owners.
func inspectWires(ctx context.Context, edges []grid.Edge, lines []grid.Line, score *Measurement) error {
	parents := make([]int, len(lines))
	for i := range parents {
		parents[i] = i
	}
	root := func(i int) int {
		for parents[i] != i {
			parents[i] = parents[parents[i]]
			i = parents[i]
		}
		return i
	}
	owners := make(map[grid.GridEdge]int)
	points := make(map[grid.Point]WireDirections)
	for i, line := range lines {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, e := range line.S {
			a, b := e[0], e[1]
			score.Columns = max(score.Columns, a.X, b.X)
			score.Top, score.Bottom = min(score.Top, a.Y, b.Y), max(score.Bottom, a.Y, b.Y)
			key := grid.OrderedSegment[grid.Point, grid.GridEdge](e[0], e[1])
			if owner, exists := owners[key]; exists {
				parents[root(i)] = root(owner)
			} else {
				owners[key] = i
			}
		}
		clear(points)
		LineDirections(grid.Path[grid.Point, grid.GridEdge](line), points)
		for _, mask := range points {
			if mask != Horizontal && mask != Vertical {
				score.Bends++
			}
		}
	}
	score.GridEdges = len(owners)
	groups := make([][]int, len(parents))
	for i := range parents {
		group := root(i)
		groups[group] = append(groups[group], i)
	}
	occupied := make(map[grid.Point]WireDirections)
	predecessor := make(map[grid.Point]grid.Point)
	neighbors := make(map[grid.Point][2]grid.Point)
	for _, group := range groups {
		if len(group) == 0 {
			continue
		}
		clear(points)
		if len(group) == 1 {
			LineDirections(grid.Path[grid.Point, grid.GridEdge](lines[group[0]]), points)
		} else if err := sharedDirections(lines, group, points, predecessor, neighbors); err != nil {
			return fmt.Errorf("source %q: %w", edges[group[0]].U, err)
		}
		for point, mask := range points {
			if prior := occupied[point]; prior != 0 {
				if !IndependentCrossing(prior, mask) {
					return fmt.Errorf("line %d touches another wire at %v", group[0], point)
				}
				score.Crossings++
			}
			occupied[point] |= mask
		}
	}
	return nil
}

func sharedDirections(lines []grid.Line, group []int,
	points map[grid.Point]WireDirections, predecessor map[grid.Point]grid.Point, neighbors map[grid.Point][2]grid.Point,
) error {
	start := grid.Path[grid.Point, grid.GridEdge](lines[group[0]]).A
	clear(predecessor)
	for _, i := range group {
		line := lines[i]
		if line.A != start {
			return fmt.Errorf("paths that share grid edges must start at the same port")
		}
		clear(neighbors)
		for _, edge := range line.S {
			a, b := edge[0], edge[1]
			addSharedNeighbor(neighbors, a, b)
			addSharedNeighbor(neighbors, b, a)
			points[a] |= WireDirection(a, b)
			points[b] |= WireDirection(b, a)
		}
		prev, next := start, neighbors[start][0]
		for {
			if p, exists := predecessor[next]; exists && p != prev {
				return fmt.Errorf("shared paths rejoin at %v", next)
			}
			predecessor[next] = prev
			if next == line.B {
				break
			}
			adjacent := neighbors[next]
			prev, next = next, nextPoint(adjacent[:], prev)
		}
	}
	delete(points, start)
	for _, i := range group {
		end := lines[i].B
		mask := points[end]
		if mask != 0 && mask&(mask-1) != 0 {
			return fmt.Errorf("shared path continues through a target port at %v", end)
		}
		delete(points, end)
	}
	return nil
}

// Geometry validation guarantees that each individual wire is a simple path.
func addSharedNeighbor(neighbors map[grid.Point][2]grid.Point, from, to grid.Point) {
	pair, exists := neighbors[from]
	if exists {
		pair[1] = to
	} else {
		pair[0] = to
	}
	neighbors[from] = pair
}

func IndependentCrossing(a, b WireDirections) bool {
	return a == Horizontal && b == Vertical || a == Vertical && b == Horizontal
}

// CanPassWire allows a step through an occupied grid point only as a straight,
// perpendicular crossing. An empty point has no wire constraint.
func CanPassWire(occupied WireDirections, incoming, outgoing int) bool {
	if occupied == 0 {
		return true
	}
	if incoming != outgoing {
		return false
	}
	direction := DirectionMasks[outgoing]
	return occupied == Horizontal && direction&Vertical != 0 ||
		occupied == Vertical && direction&Horizontal != 0
}
