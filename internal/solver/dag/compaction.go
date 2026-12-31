package dag

import (
	"context"
	"slices"

	"grid-layout-engine/internal/grid"
)

// compactDAGColumns contracts a unit strip between node columns. Existing
// paths move with the nodes, so only a successful full validation commits it.
func (p dagPlan) compactDAGColumns(ctx context.Context, best dagCandidate) dagCandidate {
	if len(p.input.FixedPositions) != 0 || best.score.GridEdges == 0 {
		return best
	}
	type span struct{ left, right int }
	bands := make([]span, 0, len(best.layout.Positions))
	for id, pos := range best.layout.Positions {
		bands = append(bands, span{pos.X, pos.X + best.layout.Widths[id]})
	}
	slices.SortFunc(bands, func(a, b span) int { return a.left - b.left })
	// Charge each full validation by the size of the layout it visits.
	work, attempts := 256<<10, 96
	gap, shifted, right := p.input.ColumnGap, 0, bands[0].right
	for _, band := range bands[1:] {
		space := band.left - right
		for cut := right - shifted; space > gap && cut < band.left-shifted; {
			cost := len(bands) + best.score.GridEdges
			if attempts == 0 || cost > work || ctx.Err() != nil {
				return best
			}
			attempts--
			work -= cost
			trial, err := p.validateCandidate(ctx, best.canvas, contractDAGColumn(best.layout, cut))
			if err != nil || !trial.betterThan(best) {
				cut++
				continue
			}
			best = trial
			shifted++
			space--
		}
		right = max(right, band.right)
	}
	return best
}

func contractDAGColumn(original Layout, cut int) Layout {
	return contractDAGColumns(original, []int{cut})
}

func contractDAGColumns(original Layout, cuts []int) Layout {
	positions, lines := grid.ContractColumns[Point, GridEdge](original.Positions, original.Lines, cuts)
	return Layout{Positions: positions, Widths: original.Widths, Lines: lines}
}

// Fold a horizontal source chain without changing the row where it joins
// the rest of the graph. Each pair of links removes two empty columns.
func (p dagPlan) foldDAGSourceChains(ctx context.Context, best dagCandidate) dagCandidate {
	if len(p.input.FixedPositions) != 0 {
		return best
	}
	work := 256 << 10
	for root := range p.ranks {
		if ctx.Err() != nil || len(p.incoming[root]) != 0 {
			continue
		}
		var chain, cuts []int
		for node := root; len(p.outgoing[node]) == 1; {
			index := p.outgoing[node][0]
			edge := p.input.Edges[index]
			next := p.index[edge.V]
			from, to := best.layout.Positions[edge.U], best.layout.Positions[edge.V]
			cut := from.X + best.layout.Widths[edge.U]
			if len(p.incoming[next]) != 1 || len(best.layout.Lines[index].S) != 1 || to.X-cut != 1 || from.Y != to.Y {
				break
			}
			chain = append(chain, index)
			cuts = append(cuts, cut)
			node = next
		}
		anchor := best.layout.Positions[p.input.Nodes[root].ID].Y
		for count := len(chain) &^ 1; count >= 2; count = (count / 2) &^ 1 {
			var folded dagCandidate
			for _, step := range []int{-2, 2} {
				if anchor+step < 0 || anchor+step >= best.canvas {
					continue
				}
				cost := len(best.layout.Positions) + best.score.GridEdges
				if ctx.Err() != nil || cost > work {
					return best
				}
				work -= cost
				result := contractDAGColumns(best.layout, cuts[:count])
				for i, index := range chain[:count] {
					edge := p.input.Edges[index]
					to := result.Positions[edge.V]
					to.Y = anchor + (1-i%2)*step
					result.Positions[edge.V] = to
					result.Lines[index] = dagVerticalLink(result.Positions[edge.U], to)
				}
				candidate, err := p.validateCandidate(ctx, best.canvas, result)
				if err == nil && candidate.occupied <= best.occupied && candidate.score.Columns < best.score.Columns &&
					candidate.betterThan(best) && candidate.betterThan(folded) {
					folded = candidate
				}
			}
			if folded.canvas != 0 {
				best = folded
				break
			}
		}
	}
	return best
}
