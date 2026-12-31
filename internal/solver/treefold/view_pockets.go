package treefold

import (
	"context"
	"maps"
	"slices"
	"sort"
)

type treeCompactionBudget struct {
	checks, routes int
}

// Try moving a small outer subtree left into space below earlier siblings.
// Candidate columns come from existing node positions and spacing boundaries.
func compactTreeFoldSubtrees(ctx context.Context, input Input, view TreeView, rowGap, columnGap int, repair map[string]bool, keepBranches bool, budget *treeCompactionBudget, routing *searchBudget) (TreeView, error) {
	const maxSubtreeNodes = 64
	const maxColumns = 16
	const maxRows = 32
	if budget.checks == 0 || budget.routes == 0 || routing.Exhausted() {
		return view, ctx.Err()
	}
	index := indexTreeRows(view.Layout.Nodes)
	for i := len(input.Nodes) - 1; i >= 0; i-- {
		node := input.Nodes[i]
		group, ok := view.Layout.Groups[node.ID]
		if !ok || group.Column+group.Width != view.Layout.Columns {
			continue
		}
		children := view.Tree[node.ID].ChildIDs
		for i := 1; i < len(children); i++ {
			id, previous := children[i], view.Layout.Nodes[children[i-1]]
			root := view.Layout.Nodes[id]
			childGroup, ok := view.Layout.Groups[id]
			if !ok || root.Column <= previous.Column || childGroup.Column+childGroup.Width != view.Layout.Columns {
				continue
			}
			ids := []string{id}
			for j := 0; j < len(ids) && len(ids) <= maxSubtreeNodes; j++ {
				ids = append(ids, view.Tree[ids[j]].ChildIDs...)
			}
			if len(ids) > maxSubtreeNodes {
				continue
			}
			moving := make(map[string]bool, len(ids))
			top, bottom := input.Rows, 0
			for _, id := range ids {
				moving[id] = true
				top = min(top, view.Layout.Nodes[id].Row)
				bottom = max(bottom, view.Layout.Nodes[id].Row+1)
			}
			columns := []int{previous.Column}
			// Earlier rows in the same column would reverse sibling order.
			// One column to the right allows a subtree to use that space.
			if keepBranches && root.Column-previous.Column > 1 {
				columns = append(columns, previous.Column+1)
			}
			right := view.Layout.Nodes[node.ID].Column + view.Layout.Nodes[node.ID].Width
			minColumn := max(previous.Column, right)
			for id, other := range view.Layout.Nodes {
				if moving[id] {
					continue
				}
				if other.Column >= minColumn && other.Column < root.Column {
					columns = append(columns, other.Column)
				}
				if delta := root.Column - other.Column - other.Width; delta > columnGap {
					x := other.Column + other.Width + columnGap
					if x >= minColumn {
						columns = append(columns, x)
					}
				}
			}
			slices.Sort(columns)
			columns = slices.Compact(columns)
			minShift := 0
			if keepBranches {
				minShift = -min(top, maxRows)
			}
			for _, x := range columns[:min(maxColumns, len(columns))] {
				for dy := min(maxRows, input.Rows-bottom); dy >= minShift; dy-- {
					if err := ctx.Err(); err != nil {
						return TreeView{}, err
					}
					if x == previous.Column && root.Row+dy <= previous.Row {
						continue
					}
					dx := x - root.Column
					if !index.subtreeFits(view, ids, moving, dx, dy, rowGap, columnGap, &budget.checks) {
						if budget.checks == 0 {
							return view, nil
						}
						continue
					}
					candidate := moveTreeFoldSubtree(input, view, ids, dx, dy)
					if candidate.Layout.Columns >= view.Layout.Columns {
						continue
					}
					if keepBranches {
						candidate.Layout.Branches = routeTreeViewKeepingBranches(ctx, input, candidate, repair, moving, routing)
					} else {
						candidate.Layout.Branches = routeTreeViewKeepingBranches(ctx, input, candidate, repair, nil, routing)
					}
					budget.routes--
					if ValidateTreeView(candidate, rowGap, columnGap) == nil &&
						occupiedTreeRows(candidate) <= occupiedTreeRows(view) {
						return candidate, ctx.Err()
					}
					if budget.routes == 0 || routing.Exhausted() {
						return view, ctx.Err()
					}
				}
			}
		}
	}
	return view, ctx.Err()
}

type treeRowNode struct {
	id   string
	rect TreeRect
}

type treeRowIndex struct {
	rows  []int
	nodes map[int][]treeRowNode
}

func indexTreeRows(nodes map[string]TreeRect) treeRowIndex {
	index := treeRowIndex{nodes: make(map[int][]treeRowNode)}
	for id, rect := range nodes {
		index.nodes[rect.Row] = append(index.nodes[rect.Row], treeRowNode{id, rect})
	}
	for row, nodes := range index.nodes {
		index.rows = append(index.rows, row)
		slices.SortFunc(nodes, func(a, b treeRowNode) int { return a.rect.Column - b.rect.Column })
	}
	slices.Sort(index.rows)
	return index
}

func (index treeRowIndex) subtreeFits(view TreeView, ids []string, moving map[string]bool, dx, dy, rowGap, columnGap int, checks *int) bool {
	for _, id := range ids {
		rect := view.Layout.Nodes[id]
		rect.Column += dx
		rect.Row += dy
		first, _ := slices.BinarySearch(index.rows, rect.Row-rowGap)
		for _, row := range index.rows[first:] {
			if row-rect.Row > rowGap {
				break
			}
			if *checks == 0 {
				return false
			}
			*checks -= 1
			nodes := index.nodes[row]
			// Valid rectangles in one row are disjoint, so their right edges are ordered too.
			start := sort.Search(len(nodes), func(i int) bool {
				return nodes[i].rect.Column+nodes[i].rect.Width > rect.Column-columnGap
			})
			for _, node := range nodes[start:] {
				if node.rect.Column-(rect.Column+rect.Width) >= columnGap {
					break
				}
				if !moving[node.id] {
					return false
				}
			}
		}
	}
	return true
}

func moveTreeFoldSubtree(input Input, view TreeView, ids []string, dx, dy int) TreeView {
	view.Layout.Nodes = maps.Clone(view.Layout.Nodes)
	view.Layout.Groups = maps.Clone(view.Layout.Groups)
	for _, id := range ids {
		node := view.Layout.Nodes[id]
		node.Column += dx
		node.Row += dy
		view.Layout.Nodes[id] = node
		if group, ok := view.Layout.Groups[id]; ok {
			group.Column += dx
			group.Row += dy
			view.Layout.Groups[id] = group
		}
	}
	view.Layout.Columns = treeRefitBounds(input, &view)
	return view
}
