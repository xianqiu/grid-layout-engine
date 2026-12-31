package directedcycle

import (
	"context"
	"slices"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
)

type cycleTrunk struct {
	source Point
	row    int
}

type cycleTrunkMove struct {
	trunk cycleTrunk
	lines []int
	near  int
	cost  int
}

func (p plan) compactTracks(ctx context.Context, view Result) (Result, error) {
	input := p.input
	input.Rows = view.Rows
	result := view.Layout
	result.Lines = slices.Clone(result.Lines)
	groups := make(map[cycleTrunk]int)
	var moves []cycleTrunkMove
	segments := 0
	for i, line := range result.Lines {
		segments += len(line.S)
		for _, edge := range line.S {
			if edge[0].Y != edge[1].Y {
				continue
			}
			key := cycleTrunk{line.A, edge[0].Y}
			at, exists := groups[key]
			if !exists {
				at = len(moves)
				groups[key] = at
				moves = append(moves, cycleTrunkMove{trunk: key, near: line.A.Y})
			}
			move := &moves[at]
			move.lines = append(move.lines, i)
			if key.row < line.A.Y {
				move.near = min(move.near, line.B.Y)
			} else {
				move.near = max(move.near, line.B.Y)
			}
			break
		}
	}
	for i := range moves {
		move := &moves[i]
		move.cost = abs(move.near-move.trunk.row) * len(move.lines)
	}
	slices.SortStableFunc(moves, func(a, b cycleTrunkMove) int { return b.cost - a.cost })
	if len(moves) == 0 || moves[0].cost == 0 {
		return view, ctx.Err()
	}

	score, err := validateLayout(ctx, input, result, view.Rows, true, p.widths)
	if err != nil {
		return view, err
	}
	occupied := make(map[GridEdge]int, score.GridEdges)
	updateOccupancy := func(line Line, delta int) {
		for _, edge := range line.S {
			key := grid.OrderedSegment[Point, GridEdge](edge[0], edge[1])
			occupied[key] += delta
		}
	}
	for _, line := range result.Lines {
		updateOccupancy(line, 1)
	}
	// Charge against the size of the full layout checked per trial.
	const maxWork = 1_500_000
	const maxRowsPerTrunk = 8
	work := maxWork
	changed := false
	for _, move := range moves {
		if move.cost == 0 || work < segments {
			break
		}
		if err := ctx.Err(); err != nil {
			return view, err
		}
		step := 1
		if move.near > move.trunk.row {
			step = -1
		}
		original := make([]Line, len(move.lines))
		for j, i := range move.lines {
			original[j] = result.Lines[i]
			updateOccupancy(original[j], -1)
		}
		for row, tries := move.near, 0; row != move.trunk.row && tries < maxRowsPerTrunk && work >= segments; row, tries = row+step, tries+1 {
			work -= segments
			nextSegments := segments
			blocked := false
			for j, i := range move.lines {
				line := original[j]
				a, b := line.A, line.B
				length := abs(a.X-b.X) + abs(a.Y-row) + abs(b.Y-row)
				line.S = make([]GridEdge, 0, length)
				line.S = gridroute.AppendTrackRun[Point, GridEdge](line.S, grid.Point(a), grid.Point{X: a.X, Y: row})
				line.S = gridroute.AppendTrackRun[Point, GridEdge](line.S, grid.Point{X: a.X, Y: row}, grid.Point{X: b.X, Y: row})
				line.S = gridroute.AppendTrackRun[Point, GridEdge](line.S, grid.Point{X: b.X, Y: row}, grid.Point(b))
				for _, edge := range line.S {
					if occupied[edge] != 0 {
						blocked = true
						break
					}
				}
				if blocked {
					break
				}
				result.Lines[i] = line
				nextSegments += length - len(original[j].S)
			}
			if blocked {
				continue
			}
			next, err := validateLayout(ctx, input, result, view.Rows, true, p.widths)
			if err == nil && less(next, score) {
				score, segments, changed = next, nextSegments, true
				original = nil
				break
			}
		}
		for j, line := range original {
			result.Lines[move.lines[j]] = line
		}
		for _, i := range move.lines {
			updateOccupancy(result.Lines[i], 1)
		}
	}
	if changed {
		view.Layout = result
	}
	return view, ctx.Err()
}
