package layout

import (
	"context"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/solver/directedcycle"
)

// buildPreferredDirectedCycleView lays out every directed edge, including
// reverse edges and self-loops, under the shared height policy.
func buildPreferredDirectedCycleView(ctx context.Context, input grid.Input, preference grid.RowPreference) (DirectedCycleView, int, error) {
	result, target, err := directedcycle.BuildPreferred(ctx, input, preference)
	if err != nil {
		return DirectedCycleView{}, target, err
	}
	return DirectedCycleView{
		GridView:    gridView(input, result.Layout, result.Rows, result.Columns),
		CycleGroups: result.Groups,
	}, target, err
}

// ValidateDirectedCycleView checks the original directed edge set, group
// boundaries, independent crossings, and complete paths to the actual ports.
func ValidateDirectedCycleView(ctx context.Context, input grid.Input, view DirectedCycleView) (WireMetrics, error) {
	result, err := readGridView(input, view.GridView)
	if err != nil {
		return WireMetrics{}, err
	}
	score, err := directedcycle.Validate(ctx, input, directedcycle.Result{Layout: result, Rows: view.Rows, Columns: view.Columns, Groups: view.CycleGroups})
	return WireMetrics(score), err
}
