package treefold

import (
	"math"

	"grid-layout-engine/internal/partition"
)

// Find the narrowest common column whose child shapes fit vertically.
// A common feeder does not need a separate horizontal header row.
func stackTreeTrackChildren(children []string, options map[string][]*treeTrackBlock, width, rows, rowGap, columnGap int) *treeTrackBlock {
	column := chooseTreeTrackColumn(children, options, rows, rowGap)
	if column.height == 0 || width > math.MaxInt-columnGap || column.width > math.MaxInt-width-columnGap {
		return nil
	}
	block := &treeTrackBlock{children: make([]treeTrackChild, len(children))}
	block.addColumn(0, children, options, column, width+columnGap, 0, rowGap)
	block.nodeRow = block.height / 2
	return block
}

type treeTrackColumn struct {
	width, height int
}

func chooseTreeTrackShape(options []*treeTrackBlock, maxWidth int) *treeTrackBlock {
	var best *treeTrackBlock
	for _, shape := range options {
		if shape.width <= maxWidth && (best == nil || shape.height < best.height) {
			best = shape
		}
	}
	return best
}

func chooseTreeTrackColumn(children []string, options map[string][]*treeTrackBlock, rows, rowGap int) treeTrackColumn {
	if len(children) > rows || len(children)-1 > (rows-len(children))/rowGap {
		return treeTrackColumn{}
	}
	gaps := (len(children) - 1) * rowGap
	high := 0
	for _, id := range children {
		for _, shape := range options[id] {
			high = max(high, shape.width)
		}
	}
	height := func(limit int) int {
		used := gaps
		for _, id := range children {
			shape := chooseTreeTrackShape(options[id], limit)
			if shape == nil || shape.height > rows-used {
				return 0
			}
			used += shape.height
		}
		return used
	}
	if height(high) == 0 {
		return treeTrackColumn{}
	}
	low := 1
	for low < high {
		middle := low + (high-low)/2
		if height(middle) == 0 {
			low = middle + 1
		} else {
			high = middle
		}
	}
	return treeTrackColumn{width: low, height: height(low)}
}

func (block *treeTrackBlock) addColumn(start int, children []string, options map[string][]*treeTrackBlock, column treeTrackColumn, x, y, rowGap int) {
	for i, id := range children {
		if i != 0 {
			y += rowGap
		}
		shape := chooseTreeTrackShape(options[id], column.width)
		block.children[start+i] = treeTrackChild{offset: Point{X: x, Y: y}, block: shape}
		y += shape.height
	}
	block.height = max(block.height, y)
	block.width = max(block.width, x+column.width)
}

// Partition ordered siblings into columns, choosing each child shape
// within the height budget of its segment.
func packTreeTrackShapes(children []string, options map[string][]*treeTrackBlock, width, rows, rowGap, columnGap int) *treeTrackBlock {
	const maxSegmentChildren = 12
	segments := partition.Ordered(len(children), width,
		func(end int, consider func(int, treeTrackColumn)) {
			for start := end - 1; start >= max(0, end-maxSegmentChildren); start-- {
				column := chooseTreeTrackColumn(children[start:end], options, rows-1, rowGap)
				if column.height == 0 {
					break
				}
				consider(start, column)
			}
		},
		func(prior int, column treeTrackColumn) (int, bool) {
			return extendTreeTrackWidth(prior, columnGap, column.width)
		},
		func(a, b int) bool { return a < b },
	)
	if len(segments) < 2 {
		return nil
	}
	block := &treeTrackBlock{children: make([]treeTrackChild, len(children)), orderedPartition: true}
	for _, segment := range segments {
		block.addColumn(segment.Start, children[segment.Start:segment.End], options, segment.Value, segment.Before+columnGap, 1, rowGap)
	}
	block.nodeRow = block.height / 2
	return block
}

func extendTreeTrackWidth(prior, gap, width int) (int, bool) {
	if gap > math.MaxInt-prior || width > math.MaxInt-prior-gap {
		return 0, false
	}
	return prior + gap + width, true
}

// Each column contains a contiguous run of children. Compare partitions by
// total width, then by how evenly the occupied height is distributed.
func packTreeTrackColumns(children []*treeTrackBlock, width, rows, rowGap, columnGap int, fit func(int, int) *treeTrackBlock) *treeTrackBlock {
	type cost struct {
		width     int
		imbalance float64
	}
	type column struct {
		width, height int
		last          *treeTrackBlock
	}
	const maxChildrenPerCandidate = 64
	segments := partition.Ordered(len(children), cost{width: width},
		func(end int, consider func(int, column)) {
			height, widest := 1, 0 // The first row carries the shared wire.
			for start := end - 1; start >= max(0, end-maxChildrenPerCandidate); start-- {
				if start < end-1 {
					prefix := children[start]
					if rowGap >= rows-height || prefix.height >= rows-height-rowGap {
						break
					}
					height += rowGap + prefix.height
					widest = max(widest, prefix.width)
				}
				last := children[end-1]
				if last.height > rows-height {
					if fit == nil {
						break
					}
					last = fit(end-1, rows-height)
					if last == nil {
						break
					}
				}
				consider(start, column{max(widest, last.width), height + last.height, last})
			}
		},
		func(prior cost, col column) (cost, bool) {
			total, ok := extendTreeTrackWidth(prior.width, columnGap, col.width)
			height := float64(col.height)
			return cost{total, prior.imbalance + height*height}, ok
		},
		func(a, b cost) bool {
			return a.width < b.width || a.width == b.width && a.imbalance < b.imbalance
		},
	)
	if segments == nil {
		return nil
	}

	result := &treeTrackBlock{width: width, children: make([]treeTrackChild, len(children))}
	for _, segment := range segments {
		x, y := segment.Before.width+columnGap, 1
		result.width = max(result.width, x+segment.Value.width)
		for i := segment.Start; i < segment.End; i++ {
			child := children[i]
			if i+1 == segment.End {
				child = segment.Value.last
			}
			result.children[i] = treeTrackChild{offset: Point{X: x, Y: y}, block: child}
			y += child.height
			if i+1 < segment.End {
				y += rowGap
			}
		}
		result.height = max(result.height, y)
	}
	result.nodeRow = result.height / 2
	return result
}
