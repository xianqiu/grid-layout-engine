package treefold

import (
	"context"
	"math"
	"slices"
	"sort"
)

type treeTailCandidate struct {
	branch, port int
	minColumn    int
}

// Compact only terminal horizontal runs. Removing the end of an unbranched
// run preserves its connectivity and cannot add a bend or occupy a new edge.
func compactTreeTrackTails(ctx context.Context, input Input, view *TreeView) error {
	const maxNeighborChecks = 64 << 10
	var candidates []treeTailCandidate
	degree := make(map[Point]int)
	for i, branch := range view.Layout.Branches {
		children := view.Tree[branch.ParentID].ChildIDs
		if len(children) < 2 {
			continue
		}
		last, previous := children[len(children)-1], children[len(children)-2]
		if len(view.Tree[last].ChildIDs) != 0 {
			continue
		}
		leaf := view.Layout.Nodes[last]
		minColumn := view.Layout.Nodes[previous].Column + 1
		if leaf.Column <= minColumn {
			continue
		}
		port := len(branch.Ports) - 1
		if branch.Ports[port] != (TreePort{NodeID: last, Port: [2]int{leaf.Column, leaf.Row}}) {
			continue
		}
		// Watch only the contiguous horizontal run that reaches the port.
		horizontal := make(map[int]bool)
		for _, edge := range branch.GridEdges {
			a, b := edge[0], edge[1]
			if a[1] == leaf.Row && b[1] == leaf.Row && b[0] >= minColumn && b[0] <= leaf.Column {
				horizontal[b[0]] = true
			}
		}
		limit := leaf.Column
		for limit > minColumn && horizontal[limit] && horizontal[limit-1] {
			limit--
		}
		if limit == leaf.Column {
			continue
		}
		minColumn = limit
		candidates = append(candidates, treeTailCandidate{i, port, minColumn})
		for x := minColumn; x <= leaf.Column; x++ {
			degree[Point{X: x, Y: leaf.Row}] = 0
			degree[Point{X: x, Y: leaf.Row + 1}] = 0
		}
	}
	if len(candidates) == 0 {
		return ctx.Err()
	}
	for _, branch := range view.Layout.Branches {
		for _, edge := range branch.GridEdges {
			for _, end := range edge {
				point := Point{X: end[0], Y: end[1]}
				if count, watched := degree[point]; watched {
					degree[point] = count + 1
				}
			}
		}
	}

	positions := make(map[string]Point, len(view.Layout.Nodes))
	widths := make(map[string]int, len(view.Layout.Nodes))
	for id, node := range view.Layout.Nodes {
		positions[id], widths[id] = Point{X: node.Column, Y: node.Row}, node.Width
	}
	var grid routingGrid
	nodeIndex := addRouterNodes(&grid, input, positions, widths)
	rows := make([]int, 0, len(grid.NodesByRow))
	for row := range grid.NodesByRow {
		rows = append(rows, row)
	}
	slices.Sort(rows)

	rowGap, columnGap := max(1, input.RowGap), max(1, input.ColumnGap)
	checks := maxNeighborChecks
	moved := false
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return err
		}
		branch := &view.Layout.Branches[candidate.branch]
		port := &branch.Ports[candidate.port]
		leaf := view.Layout.Nodes[port.NodeID]
		firstRow := sort.SearchInts(rows, leaf.Row-rowGap)
		x := leaf.Column
		for x > candidate.minColumn && checks > 0 {
			old, next := Point{X: x, Y: leaf.Row}, Point{X: x - 1, Y: leaf.Row}
			if degree[old] != 1 || degree[next] != 2 || degree[Point{X: next.X, Y: next.Y + 1}] != 0 {
				break
			}
			clear := true
			for i := firstRow; i < len(rows) && rows[i]-leaf.Row <= rowGap; i++ {
				if checks == 0 {
					clear = false
					break
				}
				checks--
				ids := grid.NodesByRow[rows[i]]
				j := sort.Search(len(ids), func(j int) bool { return grid.Nodes[ids[j]].X > next.X })
				if j != 0 {
					left := grid.Nodes[ids[j-1]]
					if next.X-(left.X+left.Width) < columnGap {
						clear = false
						break
					}
				}
			}
			if !clear {
				break
			}
			degree[old]--
			degree[next]--
			x--
		}
		if x != leaf.Column {
			branch.GridEdges = slices.DeleteFunc(branch.GridEdges, func(edge [2][2]int) bool {
				a, b := edge[0], edge[1]
				return a[1] == leaf.Row && b[1] == leaf.Row && a[0] >= x && b[0] <= leaf.Column
			})
			leaf.Column, port.Port[0] = x, x
			view.Layout.Nodes[port.NodeID] = leaf
			grid.Nodes[nodeIndex[port.NodeID]].X = x
			moved = true
		}
		if checks == 0 {
			break
		}
	}
	if moved {
		rightEdges := make(map[string]int, len(input.Nodes))
		for i := len(input.Nodes) - 1; i >= 0; i-- {
			id := input.Nodes[i].ID
			node := view.Layout.Nodes[id]
			right := node.Column + node.Width
			if group, exists := view.Layout.Groups[id]; exists {
				for _, child := range view.Tree[id].ChildIDs {
					right = max(right, rightEdges[child])
				}
				group.Width = right - group.Column
				view.Layout.Groups[id] = group
			}
			rightEdges[id] = right
		}
		view.Layout.Columns = rightEdges[view.RootID]
	}
	return nil
}

func alignFinalTrackChild(block *treeTrackBlock) bool {
	last := len(block.children) - 1
	return last > 0 && block.children[last].block.height == 1 &&
		block.children[last-1].offset.X < block.children[last].offset.X
}

type treeTrackSpan struct {
	left, right int
}

func (span *treeTrackSpan) include(left, right int) {
	if span.right == 0 {
		span.left = left
	} else {
		span.left = min(span.left, left)
	}
	span.right = max(span.right, right)
}

// Earlier subtrees constrain a column only on rows where their rectangles or
// the new column's feeder need room. Compute this before emitting any wires.
func compactTreeTrackColumns(block *treeTrackBlock, nodeWidth, rowGap, columnGap int) {
	const maxContourRows = 256
	if block.height > maxContourRows {
		for _, child := range block.children {
			nodeWidth = max(nodeWidth, child.offset.X+child.block.width)
		}
		block.width = nodeWidth
		return
	}

	contour := make([]treeTrackSpan, block.height+1)
	block.contour = contour
	maxRight := nodeWidth
	alignLast := alignFinalTrackChild(block)
	previousColumn := 0
	for start := 0; start < len(block.children); {
		originalX := block.children[start].offset.X
		end := start + 1
		for end < len(block.children) && block.children[end].offset.X == originalX {
			end++
		}
		column := block.children[start:end]
		yShift := 0
		if alignLast && end == len(block.children) {
			yShift = column[0].offset.Y
		}
		x := originalX
		if start != 0 {
			x = previousColumn + 1
			leaveGap := func(top, bottom, gap, left int) {
				for _, previous := range contour[top : bottom+1] {
					if previous.right != 0 {
						minimum := previous.right - left
						if minimum > math.MaxInt-gap {
							x = originalX
							return
						}
						x = max(x, minimum+gap)
					}
				}
			}
			last := column[len(column)-1]
			leaveGap(0, last.offset.Y-yShift+last.block.nodeRow, 2, 0)
			for _, child := range column {
				top := child.offset.Y - yShift
				for y, span := range child.block.contour {
					if span.right != 0 {
						row := top + y
						leaveGap(row-min(row, rowGap-1), row+min(block.height-row, rowGap-1), columnGap, span.left)
					}
				}
			}
		}
		for i := range column {
			child := &column[i]
			child.offset.X = x
			top := child.offset.Y - yShift
			for y, span := range child.block.contour {
				if span.right != 0 {
					contour[top+y].include(x+span.left, x+span.right)
				}
			}
			maxRight = max(maxRight, x+child.block.width)
		}
		previousColumn = x
		start = end
	}
	block.width = maxRight
	contour[block.nodeRow].include(0, nodeWidth)
	contour[block.nodeRow+1].include(0, nodeWidth)
	if len(block.children) < 2 {
		return
	}

	// Include this directory's reserved feeder corridors when its siblings
	// are compacted by the parent.
	firstX := block.children[0].offset.X
	lastX := block.children[len(block.children)-1].offset.X
	for start := 0; start < len(block.children); {
		x := block.children[start].offset.X
		end := start + 1
		for end < len(block.children) && block.children[end].offset.X == x {
			end++
		}
		top := 0
		if firstX == lastX {
			first := block.children[start]
			top = min(block.nodeRow, first.offset.Y+first.block.nodeRow)
		}
		last := block.children[end-1]
		bottom := last.offset.Y + last.block.nodeRow
		if alignLast && x == lastX {
			bottom = 0
		}
		if x == firstX {
			bottom = max(bottom, block.nodeRow)
		}
		for y := top; y <= bottom; y++ {
			contour[y].include(x-1, x-1)
		}
		start = end
	}
}

// Reclaim space beneath a subtree's root when the rest of that subtree
// extends to the right of a trailing run of leaves in the same column.
func compactTreeTrackShape(block *treeTrackBlock, width, rowGap, columnGap int) *treeTrackBlock {
	const maxRows = 256
	if block.height > maxRows {
		compactTreeTrackColumns(block, width, rowGap, columnGap)
		return block
	}
	var compact treeTrackBlock
	for start := 0; start < len(block.children); {
		end := start + 1
		for end < len(block.children) && block.children[end].offset.X == block.children[start].offset.X {
			end++
		}
		first := end
		leafWidth := 0
		for first > start && len(block.children[first-1].block.children) == 0 {
			first--
			leafWidth = max(leafWidth, block.children[first].block.width)
		}
		if first > start && first < end {
			previous := block.children[first-1]
			top := previous.offset.Y + previous.block.nodeRow + rowGap + 1
			oldTop := block.children[first].offset.Y
			if top < oldTop && leafWidth <= math.MaxInt-columnGap {
				// Contours include the subtree's nodes and reserved wire corridors.
				// Keep the entire leaf run beyond the last conflicting contour.
				for _, child := range block.children[start:first] {
					if len(child.block.contour) == 0 {
						top = max(top, child.offset.Y+child.block.height+rowGap)
						continue
					}
					for y, span := range child.block.contour {
						if span.right != 0 && span.left < leafWidth+columnGap {
							top = max(top, child.offset.Y+y+rowGap)
						}
					}
				}
				if top < oldTop {
					if compact.children == nil {
						compact = *block
						compact.children = slices.Clone(block.children)
					}
					for i := first; i < end; i++ {
						compact.children[i].offset.Y -= oldTop - top
					}
				}
			}
		}
		start = end
	}
	compactTreeTrackColumns(block, width, rowGap, columnGap)
	if compact.children == nil {
		return block
	}
	compact.height = 0
	for _, child := range compact.children {
		compact.height = max(compact.height, child.offset.Y+child.block.height)
	}
	// Keep the parent and its feeder attachment at the original row.
	compact.height = max(compact.height, compact.nodeRow+1)
	compactTreeTrackColumns(&compact, width, rowGap, columnGap)
	if compact.width > block.width ||
		compact.height == block.height && treeTrackFeederLength(&compact) >= treeTrackFeederLength(block) {
		return block
	}
	return &compact
}

// Length of the shared header and feeders. The horizontal child stubs are
// each one edge and do not change when a run moves up.
func treeTrackFeederLength(block *treeTrackBlock) int {
	first := block.children[0]
	last := block.children[len(block.children)-1]
	length := last.offset.X
	multiple := first.offset.X != last.offset.X
	alignLast := alignFinalTrackChild(block)
	for start := 0; start < len(block.children); {
		end := start + 1
		for end < len(block.children) && block.children[end].offset.X == block.children[start].offset.X {
			end++
		}
		lastInColumn := block.children[end-1]
		bottom := lastInColumn.offset.Y + lastInColumn.block.nodeRow
		if alignLast && end == len(block.children) {
			bottom = 0
		}
		if start == 0 {
			bottom = max(bottom, block.nodeRow)
		}
		top := 0
		if !multiple {
			top = min(block.nodeRow, first.offset.Y+first.block.nodeRow)
		}
		length += bottom - top
		start = end
	}
	return length
}
