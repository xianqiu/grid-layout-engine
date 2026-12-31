package directedcycle

import (
	"context"
	"slices"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
)

func (p plan) solve(ctx context.Context, rows int) (Result, error) {
	var best Result
	var bestScore gridroute.Metrics
	band := 1
	if len(p.order) >= 8 {
		band = 3
	}
	failure := grid.ErrNoLayoutFound
	type trackOption struct {
		order                 []string
		share, favorDirection bool
	}
	options := []trackOption{
		{p.order, false, false}, {p.order, true, false}, {p.order, true, true},
	}
	if !slices.Equal(p.order, p.compactOrder) {
		options = append(options, trackOption{p.compactOrder, true, false})
	}
	if !slices.Equal(p.order, p.reverseOrder) && !slices.Equal(p.compactOrder, p.reverseOrder) {
		options = append(options, trackOption{p.reverseOrder, true, false})
	}
	for _, option := range options {
		p.order = option.order
		trackPlan, err := gridroute.AssignTracks(ctx, p.input.Nodes, p.input.Edges, p.order, p.widths, band, option.favorDirection, option.share)
		if err != nil {
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			continue
		}
		needed := trackPlan.Rows()
		canvas := rows
		if canvas == 0 {
			canvas = needed
		}
		if needed > canvas {
			continue
		}
		positions, lines, _, err := gridroute.DrawTracks[Point, GridEdge, Line](ctx, trackPlan, canvas, p.input.RowGap, p.input.ColumnGap, p.isolated)
		if err != nil {
			if ctx.Err() != nil {
				return Result{}, ctx.Err()
			}
			failure = grid.ErrResourceLimit
			continue
		}
		result := Layout{Positions: positions, Widths: trackPlan.Widths(), Lines: lines}
		score, err := validateLayout(ctx, p.input, result, canvas, option.share, p.widths)
		if err != nil {
			return Result{}, err
		}
		if best.Rows == 0 || rows == 0 && canvas < best.Rows ||
			canvas == best.Rows && less(score, bestScore) {
			best = Result{Layout: result, Rows: canvas, Columns: score.Columns}
			bestScore = score
		}
	}
	if best.Rows != 0 {
		return best, nil
	}
	return Result{}, failure
}
