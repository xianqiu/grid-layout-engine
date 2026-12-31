package layout

import (
	"context"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/solver/treefold"
)

// BuildTreeView places a rooted tree.
func BuildTreeView(ctx context.Context, input grid.Input) (TreeView, error) {
	result, err := treefold.BuildTreeView(ctx, input)
	return fromTreeFoldView(result), err
}

// buildPreferredTreeView selects a tree layout using the supplied height preferences.
func buildPreferredTreeView(ctx context.Context, input grid.Input, preference grid.RowPreference) (TreeView, int, error) {
	result, target, err := treefold.BuildPreferredTreeView(ctx, input, preference)
	return fromTreeFoldView(result), target, err
}

// ValidateTreeView checks geometry and complete parent-child connectivity.
func ValidateTreeView(view TreeView, rowGap, columnGap int) error {
	return treefold.ValidateTreeView(toTreeFoldView(view), rowGap, columnGap)
}

// Share completed geometry without exposing transient routing state.
func fromTreeFoldView(view treefold.TreeView) TreeView {
	l := view.Layout
	return TreeView{RootID: view.RootID, Tree: view.Tree, Layout: TreePlacement{
		Nodes: l.Nodes, Groups: l.Groups, Columns: l.Columns, Rows: l.Rows, Branches: l.Branches,
	}}
}
func toTreeFoldView(view TreeView) treefold.TreeView {
	l := view.Layout
	return treefold.TreeView{RootID: view.RootID, Tree: view.Tree, Layout: treefold.TreePlacement{
		Nodes: l.Nodes, Groups: l.Groups, Columns: l.Columns, Rows: l.Rows, Branches: l.Branches,
	}}
}
