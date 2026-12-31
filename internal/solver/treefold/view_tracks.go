package treefold

import (
	"context"

	"grid-layout-engine/internal/limits"
)

type treeTrackBlock struct {
	width, height    int
	nodeRow          int
	children         []treeTrackChild
	orderedPartition bool
	contour          []treeTrackSpan
}

type treeTrackChild struct {
	offset Point
	block  *treeTrackBlock
}

// Each child column has its own feeder. A header row connects multiple feeders
// before entering any child subtree, so unrelated branches use disjoint space.
func placeTreeWithTracks(ctx context.Context, input Input, widths map[string]int, view TreeView, ordered, alternateHeaders bool, usedPartition *bool) (TreeView, error) {
	root, err := planTreeTrackShapes(ctx, input, widths, view, ordered, usedPartition)
	if err != nil {
		return TreeView{}, err
	}
	blocks := map[string]*treeTrackBlock{view.RootID: root}
	view.Layout.Rows, view.Layout.Columns = input.Rows, root.width
	origins := map[string]Point{view.RootID: {Y: (input.Rows - root.height) / 2}}
	belowNext := make(map[string]bool)
	remaining := limits.GridEdges
	var headers []treeTrackHeader
	view.Layout.Branches = []TreeBranch{}
	for _, node := range input.Nodes {
		if err := ctx.Err(); err != nil {
			return TreeView{}, err
		}
		id := node.ID
		block, origin := blocks[id], origins[id]
		rect := TreeRect{Column: origin.X, Row: origin.Y + block.nodeRow, Width: widths[id]}
		view.Layout.Nodes[id] = rect
		children := view.Tree[id].ChildIDs
		if len(children) == 0 {
			continue
		}

		first := block.children[0].offset
		last := block.children[len(children)-1]
		multipleColumns := first.X != last.offset.X
		below := alternateHeaders && belowNext[id] && multipleColumns
		if below {
			branch, err := placeLowerTreeTrackBranch(block, id, rect, origin, children, origins, blocks, &remaining)
			if err != nil {
				return TreeView{}, err
			}
			view.Layout.Groups[id] = TreeRect{Column: origin.X + first.X, Row: origin.Y,
				Width: block.width - first.X, Height: block.height - 1}
			view.Layout.Branches = append(view.Layout.Branches, branch)
			continue
		}
		// A one-row subtree alone in the final column can meet the header
		// directly. The header ends at its port and never crosses the subtree.
		alignLast := alignFinalTrackChild(block)
		groupTop := first.Y
		if alignLast {
			groupTop = 0
		}
		view.Layout.Groups[id] = TreeRect{
			Column: origin.X + first.X, Row: origin.Y + groupTop,
			Width: block.width - first.X, Height: block.height - groupTop,
		}
		branch := TreeBranch{ParentID: id}
		addPath := func(from, to Point) bool {
			return appendTreeTrackPath(&branch, &remaining, from, to)
		}

		start := Point{X: rect.Column + rect.Width, Y: rect.Row}
		branch.Ports = append(branch.Ports, TreePort{NodeID: id, Port: [2]int{start.X, start.Y}})
		firstFeederX := origin.X + first.X - 1
		lastFeederX := origin.X + last.offset.X - 1
		if len(children) > 1 {
			if !addPath(start, Point{X: firstFeederX, Y: start.Y}) {
				return TreeView{}, ErrResourceLimit
			}
			// Only the span between columns needs the reserved header.
			if multipleColumns && !addPath(Point{X: firstFeederX, Y: origin.Y}, Point{X: lastFeederX, Y: origin.Y}) {
				return TreeView{}, ErrResourceLimit
			}
		}
		header := treeTrackHeader{branch: len(view.Layout.Branches), left: firstFeederX, right: lastFeederX, row: origin.Y, limit: start.Y}
		feeder := Point{X: -1, Y: origin.Y}
		for i, child := range children {
			if alternateHeaders {
				belowNext[child] = belowNext[id] || multipleColumns
			}
			selected := block.children[i]
			offset := selected.offset
			if alignLast && i == len(children)-1 {
				offset.Y = 0
			}
			p := Point{X: origin.X + offset.X, Y: origin.Y + offset.Y}
			origins[child] = p
			blocks[child] = selected.block
			port := Point{X: p.X, Y: p.Y + selected.block.nodeRow}
			from := start
			if len(children) > 1 {
				x := port.X - 1
				if feeder.X != x {
					if multipleColumns {
						header.feeders = append(header.feeders, x)
						header.limit = min(header.limit, port.Y)
					}
					feeder = Point{X: x, Y: origin.Y}
					if !multipleColumns {
						feeder.Y = min(start.Y, port.Y)
					}
				}
				from = Point{X: x, Y: port.Y}
				if !addPath(feeder, from) {
					return TreeView{}, ErrResourceLimit
				}
				feeder = from
				if x == firstFeederX && start.Y > from.Y &&
					(i+1 == len(children) || block.children[i+1].offset.X != first.X) {
					if !addPath(from, Point{X: x, Y: start.Y}) {
						return TreeView{}, ErrResourceLimit
					}
				}
			}
			if !addPath(from, port) {
				return TreeView{}, ErrResourceLimit
			}
			branch.Ports = append(branch.Ports, TreePort{NodeID: child, Port: [2]int{port.X, port.Y}})
		}
		if multipleColumns && header.limit > header.row {
			headers = append(headers, header)
		}
		view.Layout.Branches = append(view.Layout.Branches, branch)
	}
	if err := compactTreeTrackHeaders(ctx, input, &view, headers); err != nil {
		return TreeView{}, err
	}
	if err := alignTreeTrackNodes(ctx, input, &view); err != nil {
		return TreeView{}, err
	}
	if err := compactTreeTrackTails(ctx, input, &view); err != nil {
		return TreeView{}, err
	}
	view.usesTracks = true
	view.orderedTracks = ordered
	return view, nil
}

// Move each ordered child column one row up, freeing the bottom lattice
// row for a shared header. The column feeders extend upwards from it.
func placeLowerTreeTrackBranch(block *treeTrackBlock, id string, rect TreeRect, origin Point, children []string, origins map[string]Point, blocks map[string]*treeTrackBlock, remaining *int) (TreeBranch, error) {
	branch := TreeBranch{ParentID: id}
	start := Point{X: rect.Column + rect.Width, Y: rect.Row}
	branch.Ports = append(branch.Ports, TreePort{NodeID: id, Port: [2]int{start.X, start.Y}})
	add := func(from, to Point) bool {
		return appendTreeTrackPath(&branch, remaining, from, to)
	}
	header := origin.Y + block.height
	first := origin.X + block.children[0].offset.X - 1
	last := origin.X + block.children[len(children)-1].offset.X - 1
	if !add(start, Point{X: first, Y: start.Y}) || !add(Point{X: first, Y: header}, Point{X: last, Y: header}) {
		return TreeBranch{}, ErrResourceLimit
	}
	previous := -1
	for i, child := range children {
		selected := block.children[i]
		if selected.offset.Y < 1 {
			return TreeBranch{}, ErrNoLayoutFound
		}
		p := Point{X: origin.X + selected.offset.X, Y: origin.Y + selected.offset.Y - 1}
		origins[child], blocks[child] = p, selected.block
		port := Point{X: p.X, Y: p.Y + selected.block.nodeRow}
		feeder := port.X - 1
		if feeder != previous {
			top := port.Y
			if feeder == first {
				top = min(top, start.Y)
			}
			if !add(Point{X: feeder, Y: top}, Point{X: feeder, Y: header}) {
				return TreeBranch{}, ErrResourceLimit
			}
			previous = feeder
		}
		if !add(Point{X: feeder, Y: port.Y}, port) {
			return TreeBranch{}, ErrResourceLimit
		}
		branch.Ports = append(branch.Ports, TreePort{NodeID: child, Port: [2]int{port.X, port.Y}})
	}
	return branch, nil
}

// Append an axis-aligned run in increasing grid order.
func appendTreeTrackPath(branch *TreeBranch, remaining *int, from, to Point) bool {
	dx, dy := to.X-from.X, to.Y-from.Y
	if dx < 0 || dy < 0 || dx > *remaining || dy > *remaining-dx {
		return false
	}
	*remaining -= dx + dy
	for from != to {
		next := from
		if next.X < to.X {
			next.X++
		} else {
			next.Y++
		}
		branch.GridEdges = append(branch.GridEdges, [2][2]int{{from.X, from.Y}, {next.X, next.Y}})
		from = next
	}
	return true
}
