package dag

import "grid-layout-engine/internal/packing"

// foldTreePlacement reuses the tree's ordered sibling packing as a placement
// candidate. The DAG router still treats every edge as an independent wire.
func (p dagPlan) foldTreePlacement(rows, gap int) (nodePlacement, bool) {
	if len(p.input.FixedPositions) != 0 || len(p.input.Edges) != len(p.input.Nodes)-1 {
		return nodePlacement{}, false
	}
	for _, incoming := range p.incoming {
		if len(incoming) > 1 {
			return nodePlacement{}, false
		}
	}
	gap = max(gap, p.input.ColumnGap)
	blocks := make(map[string]packing.ChildPacking, len(p.ranks))
	children := make([][]string, len(p.ranks))
	for i := len(p.ranks) - 1; i >= 0; i-- {
		id := p.input.Nodes[i].ID
		block := packing.ChildPacking{Width: p.widths[id], Height: 1}
		for _, edge := range p.outgoing[i] {
			children[i] = append(children[i], p.input.Edges[edge].V)
		}
		if len(children[i]) != 0 {
			packed, ok := packing.PackOrderedChildren(block.Width, len(children[i]), rows, p.input.RowGap, gap, 6, 0, func(j int) packing.ChildShape {
				child := blocks[children[i][j]]
				return packing.ChildShape{Width: child.Width, Height: child.Height, GroupHeight: child.GroupHeight}
			})
			block = packed
			if !ok {
				return nodePlacement{}, false
			}
		}
		blocks[id] = block
	}
	root := blocks[p.input.Nodes[0].ID]
	origins := make([]Point, len(p.ranks))
	origins[0] = Point{Y: (rows - root.Height) / 2}
	result := nodePlacement{widths: p.widths, positions: make(map[string]Point, len(p.ranks)), right: root.Width}
	for i, node := range p.input.Nodes {
		block, at := blocks[node.ID], origins[i]
		result.positions[node.ID] = Point{X: at.X, Y: at.Y + (block.Height-1)/2}
		for j, id := range children[i] {
			offset := block.Offsets[j]
			origins[p.index[id]] = Point{X: at.X + p.widths[node.ID] + gap + offset.X, Y: at.Y + offset.Y}
		}
	}
	return result, true
}
