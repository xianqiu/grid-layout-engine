package treefold

func MeasureTreeView(view TreeView) TreeViewMetrics {
	metrics := TreeViewMetrics{Rows: occupiedTreeRows(view), Columns: view.Layout.Columns}
	metrics.OneSidedBranches = treeBranchImbalance(view)
	for _, branch := range view.Layout.Branches {
		metrics.GridEdges += len(branch.GridEdges)
		metrics.Bends += treeTrackBends(branch)
	}
	return metrics
}

// Count families separated vertically from all of their child subtrees.
// Use actual node bounds so folded descendants count even when group bounds
// were computed before a local placement change.
func treeBranchImbalance(view TreeView) int {
	return visitOneSidedTreeBranches(view, nil)
}

// Measure excess above a 3:1 split within horizontal regions. Using regions
// prevents branches on opposite sides of the canvas from masking each other.
func treeTrackRowSkew(view TreeView) int {
	top, bottom := occupiedTreeBounds(view)
	middle := top + (bottom-top)/2
	var regions [4]struct{ upper, lower int }
	regionWidth := (view.Layout.Columns-1)/len(regions) + 1
	for _, node := range view.Layout.Nodes {
		region := &regions[node.Column/regionWidth]
		switch {
		case node.Row < middle:
			region.upper++
		case node.Row > middle || (bottom-top)%2 == 0:
			region.lower++
		}
	}
	skew := 0
	for _, region := range regions {
		if region.upper+region.lower >= 8 {
			skew += max(0, region.upper-3*region.lower, region.lower-3*region.upper)
		}
	}
	return skew
}

func visitOneSidedTreeBranches(view TreeView, visit func(string, int)) int {
	type span struct{ top, bottom int }
	order := make([]string, 0, len(view.Tree))
	order = append(order, view.RootID)
	for i := 0; i < len(order); i++ {
		order = append(order, view.Tree[order[i]].ChildIDs...)
	}
	spans := make(map[string]span, len(order))
	imbalance := 0
	for i := len(order) - 1; i >= 0; i-- {
		id := order[i]
		row := view.Layout.Nodes[id].Row
		children := view.Tree[id].ChildIDs
		bounds := span{row, row}
		if len(children) != 0 {
			descendants := spans[children[0]]
			for _, child := range children[1:] {
				childSpan := spans[child]
				descendants.top = min(descendants.top, childSpan.top)
				descendants.bottom = max(descendants.bottom, childSpan.bottom)
			}
			// A small offset is normal for branches that attach above or below a parent.
			if len(children) >= 2 && max(descendants.top-row, row-descendants.bottom) > 2 {
				imbalance++
				if visit != nil {
					visit(id, min(max(row, descendants.top), descendants.bottom))
				}
			}
			bounds = span{min(row, descendants.top), max(row, descendants.bottom)}
		}
		spans[id] = bounds
	}
	return imbalance
}

// Count bends along each source-to-child path in a track branch.
func treeTrackBends(branch TreeBranch) int {
	points := treeBranchDirections(branch)
	type step struct {
		point Point
		dir   int
		bends int
	}
	queue := make([]step, 0, len(points))
	bends := make(map[Point]int, len(points))
	for _, port := range branch.Ports {
		if port.NodeID == branch.ParentID {
			point := Point{X: port.Port[0], Y: port.Port[1]}
			queue = append(queue, step{point: point, dir: -1})
			bends[point] = 0
		}
	}
	for i := 0; i < len(queue); i++ {
		current := queue[i]
		for dir, delta := range directions {
			if points[current.point]&wireDirectionMasks[dir] == 0 {
				continue
			}
			next := Point{X: current.point.X + delta.X, Y: current.point.Y + delta.Y}
			if _, seen := bends[next]; seen {
				continue
			}
			count := current.bends
			if current.dir >= 0 && current.dir != dir {
				count++
			}
			bends[next] = count
			queue = append(queue, step{next, dir, count})
		}
	}
	total := 0
	for _, port := range branch.Ports {
		if port.NodeID != branch.ParentID {
			total += bends[Point{X: port.Port[0], Y: port.Port[1]}]
		}
	}
	return total
}

func preferTreeView(candidate, current TreeView) bool {
	if candidate.Layout.Columns != current.Layout.Columns {
		return candidate.Layout.Columns < current.Layout.Columns
	}
	a, b := MeasureTreeView(candidate), MeasureTreeView(current)
	if a.OneSidedBranches != b.OneSidedBranches {
		return a.OneSidedBranches < b.OneSidedBranches
	}
	if a.GridEdges != b.GridEdges {
		return a.GridEdges < b.GridEdges
	}
	if a.Bends != b.Bends {
		return a.Bends < b.Bends
	}
	return a.Rows < b.Rows
}
