package undirected

import (
	"context"
	"fmt"
	"math"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
	"grid-layout-engine/internal/limits"
)

type Result struct {
	grid.Layout
	Rows, Columns int
}

func prepare(input grid.Input) (*plan, error) {
	if len(input.Nodes) > limits.Nodes || len(input.Edges) > limits.LayoutEdges {
		return nil, grid.ErrInputLimit
	}
	if input.Rows < 0 {
		return nil, fmt.Errorf("%w: rowCount must be positive", grid.ErrInvalidInput)
	}
	spec := input
	spec.Rows = max(1, spec.Rows)
	widths, err := grid.ValidateInput(spec)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", grid.ErrInvalidInput, err)
	}
	if len(input.Nodes) == 0 || len(input.FixedPositions) != 0 {
		return nil, fmt.Errorf("%w: undirected layout requires nodes and does not accept fixed positions", grid.ErrInvalidInput)
	}
	return newPlan(input, widths), nil
}

func BuildPreferred(ctx context.Context, input grid.Input, preference grid.RowPreference) (Result, int, error) {
	p, err := prepare(input)
	if err != nil {
		return Result{}, 0, err
	}
	solve := func(rows int) (Result, error) {
		layout, columns, err := p.solve(ctx, rows)
		if err != nil {
			return Result{}, err
		}
		result := Result{Layout: layout, Rows: rows, Columns: columns}
		if _, err := p.validate(ctx, result); err != nil {
			return Result{}, err
		}
		if columns <= 1<<16 {
			cuts := grid.EmptyColumnCuts[grid.Point, grid.GridEdge](layout.Positions, layout.Widths, layout.Lines, columns, p.input.ColumnGap)
			if len(cuts) > 0 {
				positions, lines := grid.ContractColumns[grid.Point, grid.GridEdge](layout.Positions, layout.Lines, cuts)
				contracted := Result{
					Layout: grid.Layout{Positions: positions, Widths: layout.Widths, Lines: lines},
					Rows:   rows, Columns: columns - len(cuts),
				}
				if _, err := p.validate(ctx, contracted); err == nil {
					result = contracted
				}
			}
		}
		return result, ctx.Err()
	}
	return grid.SolvePreferredRows(p.input.Rows, preference, grid.RowSearch[Result]{Probe: solve, Baseline: func() (Result, error) {
		target := preference.Target
		if p.input.Rows > 0 {
			target = p.input.Rows
		}
		if target > math.MaxInt/2 {
			return Result{}, grid.ErrResourceLimit
		}
		return solve(max(4, 2*target, p.trackHeight(ctx)))
	}, RequiredRows: func(result Result) int { return result.Rows }})
}

func (p *plan) validate(ctx context.Context, result Result) (gridroute.Metrics, error) {
	input := p.input
	input.Rows = result.Rows
	m, err := gridroute.ValidateLayout(ctx, input, result.Layout, p.widths, false)
	if err != nil {
		return gridroute.Metrics{}, err
	}
	score := m.Metrics
	if score.Columns != result.Columns {
		return gridroute.Metrics{}, fmt.Errorf("undirected view width %d differs from occupied columns %d", result.Columns, score.Columns)
	}
	return score, nil
}

func Validate(ctx context.Context, input grid.Input, result Result) (gridroute.Metrics, error) {
	p, err := prepare(input)
	if err != nil {
		return gridroute.Metrics{}, err
	}
	return p.validate(ctx, result)
}
