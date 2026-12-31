package dag

import (
	"context"
	"maps"
	"slices"
)

// refineDAGVertical checks single-row moves while preserving unrelated wires.
func (p dagPlan) refineDAGVertical(ctx context.Context, best dagCandidate) dagCandidate {
	if len(p.input.Nodes) > 128 || len(p.input.Edges) == 0 || len(p.input.Edges) > 256 {
		return best
	}
	budget := &searchBudget{Context: ctx, Remaining: 120_000}
	validationWork := 256 << 10
	for range 2 {
		improved := false
		for i, node := range p.input.Nodes {
			if _, fixed := p.input.FixedPositions[node.ID]; fixed || len(p.incoming[i])+len(p.outgoing[i]) == 0 {
				continue
			}
			position := best.layout.Positions[node.ID]
			width := best.layout.Widths[node.ID]
			for _, dy := range [2]int{-1, 1} {
				cost := len(p.input.Nodes) + best.score.GridEdges
				if budget.Exhausted() || cost > validationWork {
					return best
				}
				moved := Point{X: position.X, Y: position.Y + dy}
				if !validPosition(moved, width, best.canvas) ||
					!fitsPlacement(p.input, best.layout.Positions, best.layout.Widths, node.ID, moved, width) {
					continue
				}
				validationWork -= cost
				positions := maps.Clone(best.layout.Positions)
				positions[node.ID] = moved
				place := nodePlacement{positions: positions, widths: best.layout.Widths, right: best.score.Columns}
				retained := p.wiresOutsideMovedNodes(best.layout.Lines, map[string]rectangle{node.ID: {moved, width}})
				result, ok := p.routeDAGWithPriority(ctx, best.canvas, place, budget, nil, retained)
				if !ok {
					continue
				}
				candidate, err := p.validateCandidate(ctx, best.canvas, result)
				if err == nil && candidate.betterThan(best) {
					best, improved = candidate, true
				}
			}
		}
		if !improved {
			break
		}
	}
	return best
}

// Rebalance a drifting terminal chain as a unit. Abutting nodes can
// alternate between two rows while keeping their one-edge connections.
func (p dagPlan) rebalanceDAGTails(ctx context.Context, best dagCandidate) dagCandidate {
	work := 256 << 10
	for sink := range p.ranks {
		if ctx.Err() != nil || len(p.outgoing[sink]) != 0 {
			continue
		}
		var tail []int
		direction := 0
		for node := sink; len(p.incoming[node]) == 1; {
			index := p.incoming[node][0]
			edge := p.input.Edges[index]
			parent := p.index[edge.U]
			if len(p.outgoing[parent]) != 1 {
				break
			}
			from, to := best.layout.Positions[edge.U], best.layout.Positions[edge.V]
			line := best.layout.Lines[index]
			step := to.Y - from.Y
			if from.X+best.layout.Widths[edge.U] != to.X || abs(step) != 2 ||
				len(line.S) != 1 || direction != 0 && direction != step {
				break
			}
			if _, fixed := p.input.FixedPositions[edge.V]; fixed {
				break
			}
			direction = step
			tail = append(tail, index)
			node = parent
		}
		if len(tail) < 3 {
			continue
		}
		slices.Reverse(tail)
		anchor := best.layout.Positions[p.input.Edges[tail[0]].U].Y
		var balanced dagCandidate
		for _, step := range [2]int{direction, -direction} {
			if anchor+step < 0 || anchor+step >= best.canvas {
				continue
			}
			cost := len(best.layout.Positions) + best.score.GridEdges
			if cost > work {
				return best
			}
			work -= cost
			result := Layout{Widths: best.layout.Widths, Positions: maps.Clone(best.layout.Positions), Lines: slices.Clone(best.layout.Lines)}
			for i, index := range tail {
				edge := p.input.Edges[index]
				to := result.Positions[edge.V]
				to.Y = anchor + (1-i%2)*step
				result.Positions[edge.V] = to
				result.Lines[index] = dagVerticalLink(result.Positions[edge.U], to)
			}
			candidate, err := p.validateCandidate(ctx, best.canvas, result)
			if err == nil && candidate.occupied <= best.occupied && !best.betterThan(candidate) &&
				candidate.betterThan(balanced) {
				balanced = candidate
			}
		}
		if balanced.canvas != 0 {
			best = balanced
		}
	}
	return best
}

func dagVerticalLink(from, to Point) Line {
	source, target := Point{X: to.X, Y: from.Y}, Point{X: to.X, Y: to.Y}
	if source.Y < target.Y {
		source.Y++
	} else {
		target.Y++
	}
	return Line{A: source, B: target, S: []GridEdge{gridEdge(source, target)}}
}
