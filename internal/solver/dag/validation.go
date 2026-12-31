package dag

import (
	"context"
	"fmt"

	"grid-layout-engine/internal/gridroute"
)

func (p dagPlan) validateCandidate(ctx context.Context, canvas int, result Layout) (dagCandidate, error) {
	input := p.input
	input.Rows = canvas
	if !dagFlowsRight(input, result) {
		return dagCandidate{}, fmt.Errorf("dependency endpoints are out of horizontal order")
	}
	m, err := gridroute.ValidateLayout(ctx, input, result, p.widths, true)
	if err != nil {
		return dagCandidate{}, err
	}
	// Fixed rows and absolute coordinates are retained.
	return dagCandidate{layout: result, score: DAGMetrics(m.Metrics), canvas: canvas, occupied: m.Bottom - m.Top, top: m.Top,
		edgeCrowding: p.hasDAGEdgeCrowding(result, m.Top, m.Bottom)}, nil
}

// Flag the severe case where almost all nodes of a branched graph are on a
// single outer row and the remainder of the height is largely used by wires.
func (p dagPlan) hasDAGEdgeCrowding(result Layout, top, bottom int) bool {
	count := len(result.Positions)
	if len(p.input.FixedPositions) != 0 || count < 8 || bottom-top < 4 {
		return false
	}
	byRow := make(map[int]int)
	for _, point := range result.Positions {
		if min(point.Y-top, bottom-point.Y-1) < (bottom-top)/4 {
			byRow[point.Y]++
		}
	}
	for _, nodes := range byRow {
		if nodes*4 >= count*3 {
			for i := range p.ranks {
				if len(p.incoming[i]) > 1 || len(p.outgoing[i]) > 1 {
					return true
				}
			}
			return false
		}
	}
	return false
}
