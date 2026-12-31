package dag

import (
	"context"
	"maps"
)

// improveDAG keeps a verified incumbent. Geometry passes run once, followed
// by a bounded search that alternates local rerouting with column compression.
func (p dagPlan) improveDAG(ctx context.Context, seed dagCandidate) dagCandidate {
	best := p.compactDAGColumns(ctx, seed)
	before := best
	best = p.refineDAGStagger(ctx, best)
	best = p.refineDAGDetours(ctx, best)
	best = p.refineDAGVertical(ctx, best)
	best = p.rebalanceDAGTails(ctx, best)
	best = p.foldDAGSourceChains(ctx, best)
	if best.betterThan(before) || !maps.Equal(best.layout.Positions, before.layout.Positions) {
		best = p.compactDAGColumns(ctx, best)
	}

	budget := &searchBudget{Context: ctx, Remaining: 48_000}
	for range 2 {
		next := p.improveDAGCoordinates(ctx, best, budget)
		if !next.betterThan(best) || budget.Canceled() {
			break
		}
		best = p.compactDAGColumns(ctx, next)
	}
	return best
}
