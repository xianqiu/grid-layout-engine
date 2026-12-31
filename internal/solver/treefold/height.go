package treefold

import (
	"context"
	"errors"

	"grid-layout-engine/internal/grid"
)

// BuildPreferredTreeView uses the shared height policy with tree-fold's
// bounded layout candidates and its constructive fallback.
func BuildPreferredTreeView(ctx context.Context, input Input, preference RowPreference) (TreeView, int, error) {
	tree, err := prepareTree(ctx, input)
	if err != nil {
		return TreeView{}, 0, err
	}
	input.Nodes = tree.nodes
	routing := newTreeRouteBudget(ctx)
	try := func(rows int) (TreeView, error) {
		spec := input
		spec.Rows = rows
		view, err := tree.solve(ctx, spec, false, routing)
		if rows > preference.Max && (grid.IsRowSearchFailure(err) || err == nil && occupiedTreeRows(view) > preference.Max) {
			// Keep a larger canvas available without using all of its rows for packing.
			compact := spec
			compact.Rows = preference.Target
			preferred, compactErr := tree.solve(ctx, compact, true, routing)
			if compactErr == nil {
				preferred.Layout.Rows = rows
				return preferred, nil
			}
			if !grid.IsRowSearchFailure(compactErr) {
				return TreeView{}, compactErr
			}
		}
		if grid.IsRowSearchFailure(err) {
			track, trackErr := tree.solve(ctx, spec, true, routing)
			if grid.IsRowSearchFailure(trackErr) {
				trackErr = errors.Join(trackErr, err)
			}
			view, err = track, trackErr
		}
		if err == nil && rows < preference.Max && rows-occupiedTreeRows(view) >= 2 {
			// A neighboring track layout may pack differently and still fit here.
			nearby := spec
			nearby.Rows++
			alternative, nearbyErr := tree.solve(ctx, nearby, true, routing)
			if nearbyErr == nil && preferTreeView(alternative, view) && fitTreeViewRows(&alternative, rows) {
				return alternative, nil
			}
			if err := ctx.Err(); err != nil {
				return TreeView{}, err
			}
		}
		return view, err
	}

	view, target, err := grid.SolvePreferredRows(input.Rows, preference, grid.RowSearch[TreeView]{Probe: try, Baseline: func() (TreeView, error) {
		unbounded := input
		unbounded.Rows = 0
		if tree.trackRows > max(input.Rows, preference.Target) {
			constructive := input
			constructive.Rows = tree.trackRows
			view, err := tree.solve(ctx, constructive, true, routing)
			if err == nil || !grid.IsRowSearchFailure(err) {
				return view, err
			}
		}
		return tree.solve(ctx, unbounded, false, routing)
	}, RequiredRows: occupiedTreeRows})
	if err != nil {
		return view, target, err
	}
	if view.Layout.Rows > target {
		fitTreeViewRows(&view, max(target, occupiedTreeRows(view)))
	}
	if !view.usesTracks {
		view, err = balanceTreeFold(ctx, input, view, routing)
		return view, target, err
	}
	input.Rows = view.Layout.Rows
	view, err = compactPreferredTreeTracks(ctx, input, view)
	if err != nil {
		return view, target, err
	}
	rowGap, columnGap := max(1, input.RowGap), max(1, input.ColumnGap)
	baselineSkew := treeTrackRowSkew(view)
	if baselineSkew >= (len(view.Tree)+3)/4 {
		alternative := TreeView{
			RootID: tree.root, Tree: tree.items,
			Layout: TreePlacement{Nodes: make(map[string]TreeRect), Groups: make(map[string]TreeRect)},
		}
		var usedPartition bool
		alternative, err = placeTreeWithTracks(ctx, input, tree.widths, alternative, view.orderedTracks, true, &usedPartition)
		if err == nil && ValidateTreeView(alternative, rowGap, columnGap) == nil {
			alternative, err = compactPreferredTreeTracks(ctx, input, alternative)
			if err != nil {
				return view, target, err
			}
			if occupiedTreeRows(alternative) <= occupiedTreeRows(view) &&
				(alternative.Layout.Columns < view.Layout.Columns ||
					alternative.Layout.Columns == view.Layout.Columns && treeTrackRowSkew(alternative) < baselineSkew) {
				view = alternative
			}
		}
	}
	view, err = balanceTreeFold(ctx, input, view, newTreeRouteBudget(ctx))
	return view, target, err
}

func compactPreferredTreeTracks(ctx context.Context, input Input, view TreeView) (TreeView, error) {
	// Each accepted move reduces the width and can expose another gap.
	routing := newTreeRouteBudget(ctx)
	budget := treeCompactionBudget{checks: 512 << 10, routes: 12}
	for budget.checks > 0 && budget.routes > 0 && !routing.Exhausted() {
		next, err := compactTreeFoldSubtrees(ctx, input, view, max(1, input.RowGap), max(1, input.ColumnGap), nil, true, &budget, routing)
		if err != nil {
			return TreeView{}, err
		}
		if next.Layout.Columns == view.Layout.Columns {
			break
		}
		view = next
	}
	return view, ctx.Err()
}

func occupiedTreeRows(view TreeView) int {
	top, bottom := occupiedTreeBounds(view)
	return bottom - top
}

func occupiedTreeBounds(view TreeView) (int, int) {
	top, bottom := view.Layout.Rows, 0
	for _, node := range view.Layout.Nodes {
		top, bottom = min(top, node.Row), max(bottom, node.Row+1)
	}
	for _, branch := range view.Layout.Branches {
		for _, edge := range branch.GridEdges {
			top = min(top, edge[0][1], edge[1][1])
			bottom = max(bottom, edge[0][1], edge[1][1])
		}
	}
	return top, bottom
}

func fitTreeViewRows(view *TreeView, rows int) bool {
	top, bottom := occupiedTreeBounds(*view)
	for _, group := range view.Layout.Groups {
		top, bottom = min(top, group.Row), max(bottom, group.Row+group.Height)
	}
	offset := max(0, bottom-rows)
	if offset > top {
		return false
	}
	if offset > 0 {
		for id, node := range view.Layout.Nodes {
			node.Row -= offset
			view.Layout.Nodes[id] = node
		}
		for id, group := range view.Layout.Groups {
			group.Row -= offset
			view.Layout.Groups[id] = group
		}
		for i := range view.Layout.Branches {
			branch := &view.Layout.Branches[i]
			for j := range branch.Ports {
				branch.Ports[j].Port[1] -= offset
			}
			for j := range branch.GridEdges {
				branch.GridEdges[j][0][1] -= offset
				branch.GridEdges[j][1][1] -= offset
			}
		}
	}
	view.Layout.Rows = rows
	return true
}
