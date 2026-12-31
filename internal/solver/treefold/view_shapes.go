package treefold

import (
	"context"
	"math"
)

// minimumTreeTrackRows is a bound for the reserved-header strategy only.
func minimumTreeTrackRows(input Input, tree map[string]TreeItem) int {
	depth := make(map[string]int, len(input.Nodes))
	rows := 1
	for _, node := range input.Nodes {
		children := tree[node.ID].ChildIDs
		next := depth[node.ID]
		if len(children) > 1 {
			next++
		}
		for _, child := range children {
			depth[child] = next
		}
		rows = max(rows, next+1)
	}
	return rows
}

// Build subtree shapes bottom-up before assigning absolute coordinates or wires.
func planTreeTrackShapes(ctx context.Context, input Input, widths map[string]int, view TreeView, ordered bool, usedPartition *bool) (*treeTrackBlock, error) {
	available := map[string]int{view.RootID: input.Rows}
	for _, node := range input.Nodes {
		children := view.Tree[node.ID].ChildIDs
		rows := available[node.ID]
		if len(children) > 1 {
			rows--
		}
		if rows < 1 {
			return nil, ErrNoLayoutFound
		}
		for _, child := range children {
			available[child] = rows
		}
	}

	options := make(map[string][]*treeTrackBlock, len(input.Nodes))
	minimums := make(map[string]int, len(input.Nodes))
	const maxFitsPerTree = 2048
	const maxFitsPerSubtree = 4
	fitsRemaining := maxFitsPerTree
	fitted := make(map[string]map[int]*treeTrackBlock)
	fit := func(id string, rows int) *treeTrackBlock {
		known := narrowestTreeTrackBlock(options[id], rows)
		if rows < minimums[id] || known != nil && known.height == rows {
			return known
		}
		if shape, ok := fitted[id][rows]; ok {
			return shape
		}
		children := view.Tree[id].ChildIDs
		if len(children) < 2 || len(fitted[id]) >= maxFitsPerSubtree || fitsRemaining == 0 {
			return known
		}
		fitsRemaining--
		alternatives, err := treeTrackOptions(children, options, widths[id], minimums[id], rows, input.RowGap, input.ColumnGap, nil, ordered)
		if err == nil {
			for _, shape := range alternatives {
				*usedPartition = *usedPartition || shape.orderedPartition
			}
			shape := narrowestTreeTrackBlock(alternatives, rows)
			if shape != nil && (known == nil || shape.width < known.width) {
				known = shape
			}
		}
		if fitted[id] == nil {
			fitted[id] = make(map[int]*treeTrackBlock)
		}
		fitted[id][rows] = known
		return known
	}
	for i := len(input.Nodes) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := input.Nodes[i].ID
		children := view.Tree[id].ChildIDs
		minimum := 1
		for _, child := range children {
			minimum = max(minimum, minimums[child])
		}
		if len(children) > 1 {
			minimum++
		}
		minimums[id] = minimum
		blocks, err := treeTrackOptions(children, options, widths[id], minimum, available[id], input.RowGap, input.ColumnGap, fit, ordered)
		if err != nil {
			return nil, err
		}
		for _, block := range blocks {
			*usedPartition = *usedPartition || block.orderedPartition
		}
		options[id] = blocks
	}

	return narrowestTreeTrackBlock(options[view.RootID], input.Rows), nil
}

func narrowestTreeTrackBlock(options []*treeTrackBlock, rows int) *treeTrackBlock {
	var best *treeTrackBlock
	for _, option := range options {
		if option.height <= rows && (best == nil || option.width < best.width ||
			option.width == best.width && option.height < best.height) {
			best = option
		}
	}
	return best
}

func treeTrackOptions(children []string, options map[string][]*treeTrackBlock, width, minRows, rows, rowGap, columnGap int, fit func(string, int) *treeTrackBlock, ordered bool) ([]*treeTrackBlock, error) {
	rowGap, columnGap = max(1, rowGap), max(1, columnGap)
	if len(children) == 0 {
		return []*treeTrackBlock{{width: width, height: 1, contour: []treeTrackSpan{{right: width}, {right: width}}}}, nil
	}
	if len(children) == 1 {
		result := make([]*treeTrackBlock, 0, len(options[children[0]]))
		if columnGap > math.MaxInt-width {
			return nil, ErrResourceLimit
		}
		x := width + columnGap
		for _, child := range options[children[0]] {
			if child.width <= math.MaxInt-x {
				shape := &treeTrackBlock{
					width: x + child.width, height: child.height, nodeRow: child.nodeRow,
					children: []treeTrackChild{{offset: Point{X: x}, block: child}},
				}
				compactTreeTrackColumns(shape, width, rowGap, columnGap)
				result = append(result, shape)
			}
		}
		if len(result) == 0 {
			return nil, ErrResourceLimit
		}
		return result, nil
	}

	result := make([]*treeTrackBlock, 0, 3)
	selected := make([]*treeTrackBlock, len(children))
	canReshape := false
	if fit != nil {
		for _, id := range children {
			if len(options[id]) > 1 {
				canReshape = true
				break
			}
		}
	}
	previous := 0
	for _, cap := range []int{minRows, minRows + (rows-minRows)/2, rows} {
		if cap == previous {
			continue
		}
		previous = cap
		best := stackTreeTrackChildren(children, options, width, cap, rowGap, max(2, columnGap))
		if best != nil {
			best = compactTreeTrackShape(best, width, rowGap, columnGap)
		}
		if ordered {
			if partition := packTreeTrackShapes(children, options, width, cap, rowGap, max(2, columnGap)); partition != nil {
				partition = compactTreeTrackShape(partition, width, rowGap, columnGap)
				if best == nil || partition.width < best.width {
					best = partition
				}
			}
		}
		// Consider narrow child blocks and shorter siblings that can share a column.
		for _, compact := range []bool{false, true} {
			usable := true
			for i, id := range children {
				limit := cap - 1
				if compact {
					shorter := narrowestTreeTrackBlock(options[id], max(1, limit/2))
					if shorter != nil {
						limit = shorter.height
					}
				}
				selected[i] = narrowestTreeTrackBlock(options[id], limit)
				usable = usable && selected[i] != nil
			}
			if !usable {
				continue
			}
			shape := packTreeTrackColumns(selected, width, cap, rowGap, max(2, columnGap), nil)
			if shape != nil {
				shape = compactTreeTrackShape(shape, width, rowGap, columnGap)
			}
			if canReshape {
				var triedFit bool
				mixed := packTreeTrackColumns(selected, width, cap, rowGap, max(2, columnGap), func(index, rows int) *treeTrackBlock {
					if len(options[children[index]]) < 2 {
						return nil
					}
					fitted := fit(children[index], rows)
					triedFit = triedFit || fitted != nil
					return fitted
				})
				if triedFit && mixed != nil {
					mixed = compactTreeTrackShape(mixed, width, rowGap, columnGap)
					if shape == nil || mixed.width < shape.width {
						shape = mixed
					}
				}
			}
			if shape != nil && (best == nil || shape.width < best.width ||
				shape.width == best.width && shape.height < best.height) {
				best = shape
			}
		}
		if best != nil {
			narrower := narrowestTreeTrackBlock(result, best.height)
			if narrower == nil || best.width < narrower.width {
				result = append(result, best)
			}
		}
	}
	if len(result) == 0 {
		return nil, ErrResourceLimit
	}
	return result, nil
}
