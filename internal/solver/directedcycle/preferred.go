package directedcycle

import (
	"context"
	"fmt"
	"slices"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
	"grid-layout-engine/internal/limits"
)

func prepare(ctx context.Context, input Input) (plan, error) {
	if len(input.Nodes) > limits.Nodes || len(input.Edges) > limits.LayoutEdges {
		return plan{}, grid.ErrInputLimit
	}
	if len(input.Nodes) == 0 || input.Rows < 0 || len(input.FixedPositions) != 0 {
		return plan{}, fmt.Errorf("%w: directed-cycle requires automatic placement and a nonempty graph", grid.ErrInvalidInput)
	}
	nodesOnly := input
	nodesOnly.Rows = 1
	widths, err := grid.ValidateNodes(nodesOnly)
	if err != nil {
		return plan{}, fmt.Errorf("%w: %v", grid.ErrInvalidInput, err)
	}
	p, err := newPlan(ctx, input, widths)
	if err != nil && ctx.Err() == nil {
		return plan{}, fmt.Errorf("%w: %v", grid.ErrInvalidInput, err)
	}
	return p, err
}

func BuildPreferred(ctx context.Context, input Input, preference grid.RowPreference) (Result, int, error) {
	p, err := prepare(ctx, input)
	if err != nil {
		return Result{}, 0, err
	}
	solve := func(rows int) (Result, error) { return p.solve(ctx, rows) }
	result, target, err := grid.SolvePreferredRows(p.input.Rows, preference, grid.RowSearch[Result]{Probe: solve, Baseline: func() (Result, error) {
		return solve(0)
	}, RequiredRows: func(result Result) int { return result.Rows }})
	if err != nil {
		return Result{}, target, err
	}
	result, err = p.refine(ctx, result)
	if err != nil {
		return Result{}, target, err
	}
	result.Groups = p.groupsFor(result.Layout)
	return result, target, nil
}

func Validate(ctx context.Context, input Input, result Result) (gridroute.Metrics, error) {
	p, err := prepare(ctx, input)
	if err != nil {
		return gridroute.Metrics{}, err
	}
	score, err := p.validate(ctx, result.Layout, result.Rows, result.Columns)
	if err != nil {
		return score, err
	}
	if !slices.EqualFunc(p.groupsFor(result.Layout), result.Groups, func(a, b CycleGroup) bool {
		return a.Column == b.Column && a.Row == b.Row && a.Width == b.Width && a.Height == b.Height && slices.Equal(a.NodeIDs, b.NodeIDs)
	}) {
		return gridroute.Metrics{}, fmt.Errorf("cycle groups differ from the strong components or their node bounds")
	}
	return score, nil
}
