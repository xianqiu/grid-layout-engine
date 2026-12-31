package treefold

import (
	"context"
	"slices"
)

type treeTrackPortRef struct {
	branch, port int
}

// Slide an internal node between its existing incoming and outgoing feeders.
func alignTreeTrackNodes(ctx context.Context, input Input, view *TreeView) error {
	incoming := make(map[string]treeTrackPortRef)
	outgoing := make(map[string]int)
	edges := 0
	for i, branch := range view.Layout.Branches {
		outgoing[branch.ParentID] = i
		edges += len(branch.GridEdges)
		for j, port := range branch.Ports {
			if port.NodeID != branch.ParentID {
				incoming[port.NodeID] = treeTrackPortRef{i, j}
			}
		}
	}
	const maxWork = 512 << 10
	work := maxWork
	validator := newTreeWireValidator()
	for _, node := range input.Nodes {
		if err := ctx.Err(); err != nil {
			return err
		}
		in, hasIn := incoming[node.ID]
		out, hasOut := outgoing[node.ID]
		if !hasIn || !hasOut {
			continue
		}
		beforeIn := view.Layout.Branches[in.branch]
		beforeOut := view.Layout.Branches[out]
		rect := view.Layout.Nodes[node.ID]
		siblings := view.Tree[beforeIn.ParentID].ChildIDs
		tried := map[int]bool{rect.Row: true}
		oldBends := -1
		for _, child := range view.Tree[node.ID].ChildIDs {
			row := view.Layout.Nodes[child].Row
			if tried[row] {
				continue
			}
			tried[row] = true
			work -= len(beforeIn.GridEdges) + len(beforeOut.GridEdges)
			if work < 0 {
				return nil
			}
			nextIn, ok := slideTreeTrackPort(beforeIn, in.port, row, -1)
			if !ok {
				continue
			}
			nextOut, ok := slideTreeTrackPort(beforeOut, 0, row, 1)
			if !ok {
				continue
			}
			if oldBends < 0 {
				oldBends = treeTrackBends(beforeIn) + treeTrackBends(beforeOut)
			}
			newBends := treeTrackBends(nextIn) + treeTrackBends(nextOut)
			if newBends > oldBends || newBends == oldBends && len(nextIn.GridEdges)+len(nextOut.GridEdges) >= len(beforeIn.GridEdges)+len(beforeOut.GridEdges) {
				continue
			}
			work -= edges + len(view.Layout.Nodes)
			if work < 0 {
				return nil
			}
			moved := rect
			moved.Row = row
			if !treeTrackNodeFits(view, input, node.ID, moved, siblings) {
				continue
			}
			view.Layout.Branches[in.branch], view.Layout.Branches[out] = nextIn, nextOut
			if validator.valid(*view) && treeTrackWiresClearNode(view, node.ID, moved) {
				view.Layout.Nodes[node.ID] = moved
				edges += len(nextIn.GridEdges) + len(nextOut.GridEdges) - len(beforeIn.GridEdges) - len(beforeOut.GridEdges)
				break
			}
			view.Layout.Branches[in.branch], view.Layout.Branches[out] = beforeIn, beforeOut
		}
	}
	return nil
}

func slideTreeTrackPort(branch TreeBranch, port, row, side int) (TreeBranch, bool) {
	old := branch.Ports[port].Port
	next := [2]int{old[0], row}
	feeder := old[0] + side
	stub := [2][2]int{old, {feeder, old[1]}}
	replacement := [2][2]int{next, {feeder, row}}
	if side < 0 {
		stub[0], stub[1] = stub[1], stub[0]
		replacement[0], replacement[1] = replacement[1], replacement[0]
	}
	index, attached := -1, false
	for i, edge := range branch.GridEdges {
		if edge == stub {
			index = i
		}
		a, b := edge[0], edge[1]
		if a[0] == feeder && b[0] == feeder && a[1] <= row && row <= b[1] {
			attached = true
		}
	}
	if index < 0 || !attached {
		return TreeBranch{}, false
	}
	branch.GridEdges = append([][2][2]int(nil), branch.GridEdges...)
	branch.GridEdges[index] = replacement
	branch.Ports = append([]TreePort(nil), branch.Ports...)
	branch.Ports[port].Port = next
	trimTreeTrackSpur(&branch, Point{X: feeder, Y: old[1]})
	return branch, true
}

// Moving a port can leave an unused tail on the original feeder.
func trimTreeTrackSpur(branch *TreeBranch, start Point) {
	masks := treeBranchDirections(*branch)
	ports := make(map[Point]bool, len(branch.Ports))
	for _, port := range branch.Ports {
		ports[Point{X: port.Port[0], Y: port.Port[1]}] = true
	}
	removed := make(map[GridEdge]bool)
	for point := start; !ports[point]; {
		mask := masks[point]
		if mask == 0 || mask&(mask-1) != 0 {
			break
		}
		for dir, direction := range wireDirectionMasks {
			if mask == direction {
				delta := directions[dir]
				next := Point{X: point.X + delta.X, Y: point.Y + delta.Y}
				removed[gridEdge(point, next)] = true
				masks[next] &^= wireDirectionMasks[len(directions)-1-dir]
				point = next
				break
			}
		}
	}
	branch.GridEdges = slices.DeleteFunc(branch.GridEdges, func(edge [2][2]int) bool {
		a, b := edge[0], edge[1]
		return removed[gridEdge(Point{X: a[0], Y: a[1]}, Point{X: b[0], Y: b[1]})]
	})
}

func treeTrackNodeFits(view *TreeView, input Input, id string, rect TreeRect, siblings []string) bool {
	rowGap, columnGap := max(1, input.RowGap), max(1, input.ColumnGap)
	for otherID, other := range view.Layout.Nodes {
		if otherID != id && rect.Row-other.Row <= rowGap && other.Row-rect.Row <= rowGap &&
			rect.Column-(other.Column+other.Width) < columnGap && other.Column-(rect.Column+rect.Width) < columnGap {
			return false
		}
	}
	for i, sibling := range siblings {
		if sibling != id {
			continue
		}
		if i > 0 {
			previous := view.Layout.Nodes[siblings[i-1]]
			if previous.Column == rect.Column && previous.Row >= rect.Row {
				return false
			}
		}
		if i+1 < len(siblings) {
			next := view.Layout.Nodes[siblings[i+1]]
			if next.Column == rect.Column && next.Row <= rect.Row {
				return false
			}
		}
		return true
	}
	return false
}

func treeTrackWiresClearNode(view *TreeView, id string, rect TreeRect) bool {
	for _, branch := range view.Layout.Branches {
		var port [2]int
		hasPort := false
		for _, endpoint := range branch.Ports {
			if endpoint.NodeID == id {
				port, hasPort = endpoint.Port, true
				break
			}
		}
		for _, edge := range branch.GridEdges {
			for _, p := range edge {
				if p[0] >= rect.Column && p[0] <= rect.Column+rect.Width &&
					p[1] >= rect.Row && p[1] <= rect.Row+1 && (!hasPort || p != port) {
					return false
				}
			}
		}
	}
	return true
}
