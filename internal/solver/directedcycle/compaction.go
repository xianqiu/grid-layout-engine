package directedcycle

import (
	"context"
	"grid-layout-engine/internal/grid"
)

// Contract strips that contain neither nodes nor vertical wires. Retain one
// routing column so opposite boundaries cannot collapse onto one another.
func (p plan) compactCycleColumns(ctx context.Context, view Result) Result {
	result := view.Layout
	if view.Columns > 1<<16 {
		return view
	}
	cuts := grid.EmptyColumnCuts[Point, GridEdge](result.Positions, result.Widths, result.Lines, view.Columns, p.input.ColumnGap)
	if len(cuts) == 0 || ctx.Err() != nil {
		return view
	}
	positions, lines := grid.ContractColumns[Point, GridEdge](result.Positions, result.Lines, cuts)
	contracted := Layout{Positions: positions, Widths: result.Widths, Lines: lines}
	candidate := Result{Layout: contracted, Rows: view.Rows, Columns: view.Columns - len(cuts)}
	if _, err := p.validate(ctx, candidate.Layout, candidate.Rows, candidate.Columns); err == nil {
		return candidate
	}
	return view
}
