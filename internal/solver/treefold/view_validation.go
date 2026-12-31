package treefold

import (
	"context"
	"fmt"

	"grid-layout-engine/internal/grid"
)

// ValidateTreeView checks the geometry and complete parent-child connectivity
// of a tree layout. The gaps describe the placement that produced the view.
func ValidateTreeView(view TreeView, rowGap, columnGap int) error {
	l := view.Layout
	if l.Rows < 1 || l.Columns < 1 || len(l.unrouted) != 0 || len(l.Nodes) != len(view.Tree) {
		return fmt.Errorf("invalid or incomplete tree canvas")
	}
	positions := make(map[string]Point, len(l.Nodes))
	widths := make(map[string]int, len(l.Nodes))
	nodes := Input{Nodes: make([]Node, 0, len(l.Nodes))}
	parents := make(map[string]string, len(l.Nodes))
	rows := make(map[int][]grid.Rectangle)
	for id, item := range view.Tree {
		rect, exists := l.Nodes[id]
		if !exists || rect.Row < 0 || rect.Row >= l.Rows || rect.Column < 0 ||
			rect.Column >= l.Columns || rect.Width < 1 || rect.Width > l.Columns-rect.Column {
			return fmt.Errorf("node %q exceeds canvas bounds", id)
		}
		if rect.Height < 0 || rect.Height > 1 {
			return fmt.Errorf("node %q must occupy one row", id)
		}
		positions[id], widths[id] = Point{X: rect.Column, Y: rect.Row}, rect.Width
		rows[rect.Row] = append(rows[rect.Row], grid.Rectangle{ID: id, Point: positions[id], Width: rect.Width})
		nodes.Nodes = append(nodes.Nodes, Node{ID: id})
		previous := rect
		for i, child := range item.ChildIDs {
			childRect, exists := l.Nodes[child]
			_, alreadyAttached := parents[child]
			if !exists || child == view.RootID || alreadyAttached || childRect.Column < rect.Column ||
				childRect.Column-rect.Column < rect.Width {
				return fmt.Errorf("invalid parent-child placement %q → %q", id, child)
			}
			if i > 0 && (childRect.Column < previous.Column || childRect.Column == previous.Column && childRect.Row <= previous.Row) {
				return fmt.Errorf("children of %q are out of order", id)
			}
			previous = childRect
			parents[child] = id
		}
	}
	if _, exists := l.Nodes[view.RootID]; !exists || len(parents) != len(l.Nodes)-1 {
		return fmt.Errorf("missing root or parent relationship")
	}

	for id, group := range l.Groups {
		if len(view.Tree[id].ChildIDs) == 0 || group.Column < 0 || group.Row < 0 ||
			group.Width < 1 || group.Height < 1 || group.Width > l.Columns-group.Column || group.Height > l.Rows-group.Row {
			return fmt.Errorf("invalid subtree group for %q", id)
		}
	}
	if err := grid.ValidateGaps(context.Background(), rowGap, columnGap, rows); err != nil {
		return err
	}
	router := routingGrid{Rows: l.Rows, Right: l.Columns}
	index := addRouterNodes(&router, nodes, positions, widths)

	connected := make(map[string]bool, len(parents))
	for _, branch := range l.Branches {
		if len(branch.GridEdges) == 0 {
			return fmt.Errorf("empty branch for %q", branch.ParentID)
		}
		ports := make(map[Point]int, len(branch.Ports))
		for _, port := range branch.Ports {
			r, exists := l.Nodes[port.NodeID]
			p := Point{X: port.Port[0], Y: port.Port[1]}
			if !exists || p.X < r.Column || p.X > r.Column+r.Width || (p.Y != r.Row && p.Y != r.Row+1) {
				return fmt.Errorf("invalid port on %q", port.NodeID)
			}
			if port.NodeID != branch.ParentID {
				parent, exists := parents[port.NodeID]
				if !exists || parent != branch.ParentID || connected[port.NodeID] {
					return fmt.Errorf("invalid connection to %q", port.NodeID)
				}
				connected[port.NodeID] = true
			}
			ports[p] = index[port.NodeID]
		}
		for _, edge := range branch.GridEdges {
			a, b := Point{X: edge[0][0], Y: edge[0][1]}, Point{X: edge[1][0], Y: edge[1][1]}
			if !router.Within(a) || !router.Within(b) || abs(a.X-b.X)+abs(a.Y-b.Y) != 1 {
				return fmt.Errorf("invalid grid edge in branch %q", branch.ParentID)
			}
			if start, hasStart := ports[a]; hasStart {
				if end, hasEnd := ports[b]; hasEnd && start == end {
					return fmt.Errorf("branch %q runs along a node boundary", branch.ParentID)
				}
			}
			for _, point := range [2]Point{a, b} {
				selected := -1
				if id, exists := ports[point]; exists {
					selected = id
				}
				if !router.Clear(point, selected) {
					return fmt.Errorf("branch %q touches a node outside its port at %v", branch.ParentID, point)
				}
			}
		}
	}
	if len(connected) != len(parents) || !validTreeViewWires(view) {
		return fmt.Errorf("invalid tree wiring or missing connection")
	}
	return nil
}
