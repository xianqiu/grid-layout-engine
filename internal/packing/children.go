package packing

import "math"

type ChildShape struct {
	Width, Height int
	GroupHeight   int
}

type ChildPacking struct {
	Width, Height           int
	GroupWidth, GroupHeight int
	Offsets                 []Offset
}

// PackOrderedChildren stacks consecutive children and distributes runs of
// leaves across columns within the available height. The caller sets the leaf
// count per column and the number of rows to reserve for wires.
func PackOrderedChildren(parentWidth, count, rows, rowGap, columnGap int, leafRowLimit, bypassRows int, childAt func(int) ChildShape) (ChildPacking, bool) {
	if rows != 0 && leafRowLimit < 1 {
		return ChildPacking{}, false
	}
	block := ChildPacking{Width: parentWidth, Offsets: make([]Offset, count)}
	overflow := false
	add := func(a, b int) int {
		if b > math.MaxInt-a {
			overflow = true
			return 0
		}
		return a + b
	}
	unbounded := rows == 0
	leafRows := 0
	if !unbounded {
		leafRows = min(leafRowLimit, 1+(rows-1)/(1+min(rowGap, rows-1)))
	}
	x, y, bandWidth := 0, 0, 0
	place := func(width, height int) Offset {
		if !unbounded && y != 0 && (rowGap > rows-y || height > rows-y-rowGap) {
			x = add(add(x, bandWidth), columnGap)
			y, bandWidth = 0, 0
		}
		if y != 0 {
			y = add(y, rowGap)
		}
		origin := Offset{x, y}
		y = add(y, height)
		bandWidth = max(bandWidth, width)
		block.GroupWidth = max(block.GroupWidth, add(x, width))
		block.GroupHeight = max(block.GroupHeight, y)
		return origin
	}
	for first := 0; first < count; {
		child := childAt(first)
		if unbounded || child.GroupHeight != 0 {
			block.Offsets[first] = place(child.Width, child.Height)
			first++
			continue
		}
		last := first + 1
		for last < count && childAt(last).GroupHeight == 0 {
			last++
		}
		offsets := block.Offsets[first:last]
		columnRows := leafRows
		if bypassRows > 0 && len(offsets) > leafRows {
			availableRows := max(1, rows-bypassRows)
			columnRows = min(leafRows, 1+(availableRows-1)/(1+min(rowGap, availableRows-1)))
		}
		runWidth, runHeight := 0, 0
		columns := 1 + (len(offsets)-1)/columnRows
		for start := first; start < last; {
			// Distribute the remaining children evenly across the remaining columns.
			end := start + 1 + (last-start-1)/columns
			columns--
			height, width := 0, 0
			for i := start; i < end; i++ {
				if i > start {
					height = add(height, rowGap)
				}
				offsets[i-first] = Offset{X: runWidth, Y: height}
				height = add(height, 1)
				width = max(width, childAt(i).Width)
			}
			runWidth = add(runWidth, width)
			runHeight = max(runHeight, height)
			if end < last {
				runWidth = add(runWidth, columnGap)
			}
			start = end
		}
		origin := place(runWidth, runHeight)
		for i := range offsets {
			offsets[i] = Offset{add(origin.X, offsets[i].X), add(origin.Y, offsets[i].Y)}
		}
		if len(offsets) > columnRows {
			// A later sibling must not return to a column preceding the end of this run.
			y = rows
		}
		first = last
	}
	block.Width = add(add(block.Width, columnGap), block.GroupWidth)
	block.Height = block.GroupHeight
	if overflow {
		return ChildPacking{}, false
	}
	return block, true
}
