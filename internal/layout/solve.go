package layout

import (
	"context"
	"fmt"

	"grid-layout-engine/internal/grid"
)

func Solve(ctx context.Context, req Job) (Result, error) {
	if len(req.Input.FixedPositions) > 0 && req.Kind != "dag" {
		return Result{}, fmt.Errorf("%w: fixedPositions are only supported by DAG layout", grid.ErrInvalidInput)
	}
	result := Result{Kind: req.Kind}
	var err error
	switch req.Kind {
	case "tree":
		var view TreeView
		view, result.TargetRows, err = buildPreferredTreeView(ctx, req.Input, req.Preference)
		if err == nil {
			result.View = view
			result.Warnings = treeScaleWarnings(req.Input, view)
		}
	case "dag":
		result.View, result.TargetRows, err = buildPreferredDAGView(ctx, req.Input, req.Preference)
		result.Warnings = warnLimit(result.Warnings, "DAG", "nodes", len(req.Input.Nodes), 1000)
		result.Warnings = warnLimit(result.Warnings, "DAG", "edges", len(req.Input.Edges), 2000)
	case "directed-cycle":
		result.View, result.TargetRows, err = buildPreferredDirectedCycleView(ctx, req.Input, req.Preference)
	case "undirected":
		result.View, result.TargetRows, err = buildPreferredUndirectedView(ctx, req.Input, req.Preference)
	default:
		return Result{}, fmt.Errorf("%w: unsupported layoutType %q", grid.ErrInvalidInput, req.Kind)
	}
	if err != nil {
		return Result{}, err
	}
	result.Warnings = withHeightWarning(req, result.Warnings, result.View.CanvasRows(), result.TargetRows)
	return result, nil
}
