package treefold

import (
	"context"
	"slices"
)

type treeTrackHeader struct {
	branch, left, right int
	row, limit          int
	feeders             []int
}

// Lower a reserved cross-column wire along its feeders without moving ports.
func compactTreeTrackHeaders(ctx context.Context, input Input, view *TreeView, headers []treeTrackHeader) error {
	if len(headers) == 0 {
		return ctx.Err()
	}
	positions := make(map[string]Point, len(view.Layout.Nodes))
	widths := make(map[string]int, len(view.Layout.Nodes))
	for id, rect := range view.Layout.Nodes {
		positions[id], widths[id] = Point{X: rect.Column, Y: rect.Row}, rect.Width
	}
	var grid routingGrid
	addRouterNodes(&grid, input, positions, widths)
	const maxShift = 8
	const maxValidationWork = 512 << 10
	work, edges := maxValidationWork, 0
	for _, branch := range view.Layout.Branches {
		edges += len(branch.GridEdges)
	}
	for _, header := range headers {
		branch := &view.Layout.Branches[header.branch]
		original := branch.GridEdges
		for row := min(header.limit, header.row+maxShift); row > header.row; row-- {
			if err := ctx.Err(); err != nil {
				return err
			}
			work -= header.right - header.left + 1
			if work < 0 {
				return nil
			}
			clear := true
			for x := header.left; x <= header.right; x++ {
				if !grid.Clear(Point{X: x, Y: row}, -1) {
					clear = false
					break
				}
			}
			if !clear {
				continue
			}
			if work < edges {
				return nil
			}
			work -= edges
			candidate := make([][2][2]int, 0, len(original))
			for _, edge := range original {
				a, b := edge[0], edge[1]
				if a[1] == header.row && b[1] == header.row && a[0] >= header.left && b[0] <= header.right {
					continue
				}
				if a[0] == b[0] && a[1] >= header.row && b[1] <= row {
					if _, found := slices.BinarySearch(header.feeders, a[0]); found {
						continue
					}
				}
				candidate = append(candidate, edge)
			}
			for x := header.left; x < header.right; x++ {
				candidate = append(candidate, [2][2]int{{x, row}, {x + 1, row}})
			}
			if len(candidate) >= len(original) {
				continue
			}
			branch.GridEdges = candidate
			if validTreeViewWires(*view) {
				edges -= len(original) - len(candidate)
				break
			}
			branch.GridEdges = original
		}
	}
	return ctx.Err()
}
