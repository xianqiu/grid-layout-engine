package layout

import (
	"context"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/solver/undirected"
)

// buildPreferredUndirectedView lays out a simple undirected graph without
// assigning a direction to its edges.
func buildPreferredUndirectedView(ctx context.Context, input grid.Input, preference grid.RowPreference) (GridView, int, error) {
	result, target, err := undirected.BuildPreferred(ctx, input, preference)
	if err != nil {
		return GridView{}, target, err
	}
	return gridView(input, result.Layout, result.Rows, result.Columns), target, err
}

// ValidateUndirectedView verifies every edge without permitting shared segments.
func ValidateUndirectedView(ctx context.Context, input grid.Input, view GridView) (WireMetrics, error) {
	result, err := readGridView(input, view)
	if err != nil {
		return WireMetrics{}, err
	}
	score, err := undirected.Validate(ctx, input, undirected.Result{Layout: result, Rows: view.Rows, Columns: view.Columns})
	return WireMetrics(score), err
}
