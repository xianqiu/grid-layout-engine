package layout

import (
	"context"
	"fmt"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/solver/dag"
)

// buildPreferredDAGView lays out the transitively reduced DAG.
func buildPreferredDAGView(ctx context.Context, input grid.Input, preference grid.RowPreference) (GridView, int, error) {
	result, target, err := dag.BuildPreferred(ctx, input, preference)
	if err != nil {
		return GridView{}, target, err
	}
	return gridView(result.Input, result.Layout, result.Rows, result.Columns), target, nil
}

// ValidateDAGView checks the reduced edge set, node geometry, ports, and
// independent crossings. It also reports the layout's objective scores.
func ValidateDAGView(ctx context.Context, input grid.Input, view GridView) (WireMetrics, error) {
	plan, err := dag.Prepare(ctx, input)
	if err != nil {
		return WireMetrics{}, err
	}
	result, err := readGridView(plan.Input(), view)
	if err != nil {
		return WireMetrics{}, err
	}
	score, err := plan.Validate(ctx, view.Rows, result)
	if err == nil && view.Columns != score.Columns {
		err = fmt.Errorf("DAG view width %d differs from occupied columns %d", view.Columns, score.Columns)
	}
	return WireMetrics(score), err
}
