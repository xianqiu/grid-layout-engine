package dag

import (
	"context"
	"maps"
	"math"
)

// staggerDAG packs each node against its own prerequisites and obstacles.
// Incomparable nodes can share columns even when their ranks differ.
func (p dagPlan) staggerDAG(rows, dependencyGap, padding int) (nodePlacement, bool) {
	place := nodePlacement{
		positions: make(map[string]Point, len(p.ranks)),
		widths:    p.widths,
	}
	gap := max(dependencyGap, p.input.ColumnGap)
	if dependencyGap > 0 {
		dependencyGap = gap
	}
	padding = max(padding, p.input.RowGap)
	byRow := make([][]rectangle, rows)
	for i, node := range p.input.Nodes {
		width := place.widths[node.ID]
		left, preferred := 0, (rows-1)/2
		for _, index := range p.incoming[i] {
			from := p.input.Edges[index].U
			previous := place.positions[from]
			right := previous.X + place.widths[from]
			if right > math.MaxInt-dependencyGap {
				return nodePlacement{}, false
			}
			if right+dependencyGap > left {
				left, preferred = right+dependencyGap, previous.Y
			}
		}
		best := Point{X: math.MaxInt}
		for y := range rows {
			x := left
			for {
				if x > math.MaxInt-width {
					x = math.MaxInt
					break
				}
				next := x
				for j := y - min(y, padding); j <= y+min(rows-1-y, padding); j++ {
					for _, obstacle := range byRow[j] {
						if x-(obstacle.X+obstacle.width) >= gap || obstacle.X-(x+width) >= gap {
							continue
						}
						right := obstacle.X + obstacle.width
						if right > math.MaxInt-gap {
							next = math.MaxInt
						} else {
							next = max(next, right+gap)
						}
					}
				}
				if next == x || next > best.X {
					x = next
					break
				}
				x = next
			}
			if x < best.X || x == best.X && abs(y-preferred) < abs(best.Y-preferred) {
				best = Point{X: x, Y: y}
			}
		}
		if best.X == math.MaxInt || width > math.MaxInt-best.X {
			return nodePlacement{}, false
		}
		place.positions[node.ID] = best
		byRow[best.Y] = append(byRow[best.Y], rectangle{best, width})
		place.right = max(place.right, best.X+width)
	}
	return place, true
}

func (p dagPlan) refineDAGStagger(ctx context.Context, best dagCandidate) dagCandidate {
	if len(p.input.FixedPositions) != 0 || len(p.ranks) > 128 || best.canvas > 64 || len(p.input.Edges) == 0 {
		return best
	}
	budget := &searchBudget{Context: ctx, Remaining: 150_000}
	for _, option := range [][2]int{{2, 2}, {3, 2}, {4, 2}, {2, 3}, {4, 3}, {6, 3}, {0, 1}, {0, 2}, {0, 3}} {
		if budget.Exhausted() {
			break
		}
		place, ok := p.staggerDAG(best.canvas, option[0], option[1])
		if !ok || !best.edgeCrowding && place.right > best.score.Columns || !p.fitsCuts(place, best.canvas, false) {
			continue
		}
		result, ok := p.routeCompact(ctx, best.canvas, place, budget)
		if !ok {
			continue
		}
		candidate, err := p.validateCandidate(ctx, best.canvas, result)
		if err != nil {
			continue
		}
		candidate = p.compactDAGColumns(ctx, candidate)
		if candidate.betterThan(best) {
			best = candidate
		}
	}
	return p.refineDAGAbutments(ctx, best, &searchBudget{Context: ctx, Remaining: 120_000})
}

// Close a one-column gap by moving a locally constrained endpoint vertically.
// The width saved by the cut applies to the whole right-hand side.
func (p dagPlan) refineDAGAbutments(ctx context.Context, best dagCandidate, budget *searchBudget) dagCandidate {
	attempts := 32
	for _, edge := range p.input.Edges {
		u, v := best.layout.Positions[edge.U], best.layout.Positions[edge.V]
		cut := u.X + best.layout.Widths[edge.U]
		if v.X-cut != 1 {
			continue
		}
		clear := true
		for id, pos := range best.layout.Positions {
			if pos.X <= cut && pos.X+best.layout.Widths[id] > cut {
				clear = false
				break
			}
		}
		if !clear {
			continue
		}
		shifted := best.layout
		shifted.Positions = maps.Clone(best.layout.Positions)
		for id, pos := range shifted.Positions {
			if pos.X > cut {
				pos.X--
				shifted.Positions[id] = pos
			}
		}
		accepted := false
		for _, ends := range [][2]string{{edge.V, edge.U}, {edge.U, edge.V}} {
			if accepted {
				break
			}
			id, peer := ends[0], ends[1]
			pos := shifted.Positions[id]
			peerRow := shifted.Positions[peer].Y
			for _, delta := range []int{-1, 1} {
				if attempts == 0 || budget.Exhausted() {
					return best
				}
				row := peerRow + delta*(min(p.input.RowGap, best.canvas)+1)
				moved := Point{X: pos.X, Y: row}
				if row < 0 || row >= best.canvas || !fitsPlacement(p.input, shifted.Positions, shifted.Widths, id, moved, shifted.Widths[id]) {
					continue
				}
				attempts--
				shifted.Positions[id] = moved
				place := nodePlacement{positions: shifted.Positions, widths: shifted.Widths, right: best.score.Columns - 1}
				result, ok := p.routeCompact(ctx, best.canvas, place, budget)
				if ok {
					candidate, err := p.validateCandidate(ctx, best.canvas, result)
					if err == nil && candidate.betterThan(best) {
						best, accepted = candidate, true
						break
					}
				}
				shifted.Positions[id] = pos
			}
		}
	}
	return best
}
