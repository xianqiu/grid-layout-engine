// Package packing places fixed shapes in bounded grid space.
package packing

import (
	"context"
	"slices"
)

// Span covers inclusive grid coordinates on one row.
type Span struct{ Left, Right int }

type Offset struct{ X, Y int }

// Item is a fixed shape with spans relative to its top-left corner.
// Rows includes both boundary rows. Top and Bottom bound its allowed rows.
type Item struct {
	Rows        [][]Span
	Width       int
	Top, Bottom int
}

type Status uint8

const (
	Placed Status = iota
	NoPlacement
	BudgetExhausted
	Canceled
)

// PackGrid places items in input order, preferring the leftmost free
// position and then the one nearest the middle of the item's allowed band.
// If the first pass cannot place every item, a second pass prioritizes
// items with fewer legal rows and then wider items. Both share the budget.
// NoPlacement reports a failed attempt. It does not prove infeasibility.
func PackGrid(ctx context.Context, columns int, occupied [][]Span, items []Item, columnPadding, rowPadding, budget int) ([]Offset, Status) {
	var blocked []Span
	offsets, status := packInOrder(ctx, columns, occupied, items, nil, columnPadding, rowPadding, &budget, &blocked)
	if status != NoPlacement || len(items) < 2 || budget <= 0 {
		return offsets, status
	}

	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		first, second := items[a], items[b]
		firstRows := first.Bottom - first.Top - len(first.Rows)
		secondRows := second.Bottom - second.Top - len(second.Rows)
		if firstRows != secondRows {
			return firstRows - secondRows
		}
		return second.Width - first.Width
	})
	if slices.IsSorted(order) {
		return nil, NoPlacement
	}
	return packInOrder(ctx, columns, occupied, items, order, columnPadding, rowPadding, &budget, &blocked)
}

func packInOrder(ctx context.Context, columns int, occupied [][]Span, items []Item, order []int, columnPadding, rowPadding int, budget *int, blocked *[]Span) ([]Offset, Status) {
	index := make([][]Span, len(occupied))
	for y, spans := range occupied {
		index[y] = mergeSpans(slices.Clone(spans))
	}
	positions := make([]Offset, len(items))
	for indexInOrder := range items {
		i := indexInOrder
		if order != nil {
			i = order[indexInOrder]
		}
		item := items[i]
		at, status := findOffset(ctx, index, columns, item, budget, blocked)
		if status != Placed {
			return nil, status
		}
		positions[i] = at
		for dy, spans := range item.Rows {
			y := at.Y + dy
			for _, span := range spans {
				reserved := Span{at.X + span.Left - columnPadding, at.X + span.Right + columnPadding}
				for row := max(0, y-rowPadding); row <= min(len(index)-1, y+rowPadding); row++ {
					index[row] = mergeSpans(append(index[row], reserved))
				}
			}
		}
	}
	return positions, Placed
}

func findOffset(ctx context.Context, occupied [][]Span, columns int, item Item, budget *int, scratch *[]Span) (Offset, Status) {
	height := len(item.Rows) - 1
	best := Offset{X: columns + 1}
	blocked := *scratch
	distance := func(y int) int {
		delta := 2*y + height - item.Top - item.Bottom
		return max(delta, -delta)
	}
	for y := item.Top; y+height <= item.Bottom; y++ {
		if ctx.Err() != nil {
			return Offset{}, Canceled
		}
		blocked = blocked[:0]
		*budget -= len(item.Rows)
		if *budget < 0 {
			return Offset{}, BudgetExhausted
		}
		for dy, spans := range item.Rows {
			if ctx.Err() != nil {
				return Offset{}, Canceled
			}
			for _, span := range spans {
				conflicts := occupied[y+dy]
				if len(conflicts) > *budget {
					return Offset{}, BudgetExhausted
				}
				*budget -= len(conflicts)
				for i, other := range conflicts {
					if i%256 == 0 && ctx.Err() != nil {
						return Offset{}, Canceled
					}
					blocked = append(blocked, Span{other.Left - span.Right, other.Right - span.Left})
				}
			}
		}
		*scratch = blocked
		slices.SortFunc(blocked, func(a, b Span) int { return a.Left - b.Left })
		x := 0
		for _, span := range blocked {
			if span.Left > x {
				break
			}
			x = max(x, span.Right+1)
		}
		if x+item.Width <= columns && (x < best.X || x == best.X && distance(y) < distance(best.Y)) {
			best = Offset{x, y}
		}
	}
	if best.X > columns {
		return Offset{}, NoPlacement
	}
	return best, Placed
}

func mergeSpans(spans []Span) []Span {
	slices.SortFunc(spans, func(a, b Span) int { return a.Left - b.Left })
	out := spans[:0]
	for _, span := range spans {
		if n := len(out); n > 0 && span.Left <= out[n-1].Right+1 {
			out[n-1].Right = max(out[n-1].Right, span.Right)
		} else {
			out = append(out, span)
		}
	}
	return out
}
