// Package dag places and routes directed acyclic graphs.
package dag

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"grid-layout-engine/internal/graph"
	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
	"grid-layout-engine/internal/limits"
)

type Result struct {
	Input         grid.Input
	Layout        grid.Layout
	Rows, Columns int
}

type (
	Input         = grid.Input
	Layout        = grid.Layout
	Point         = grid.Point
	Node          = grid.Node
	Line          = grid.Line
	GridEdge      = grid.GridEdge
	Edge          = grid.Edge
	RowPreference = grid.RowPreference
	searchBudget  = gridroute.Budget
)

var (
	ErrNoLayoutFound = grid.ErrNoLayoutFound
	ErrInvalidInput  = grid.ErrInvalidInput
	ErrInputLimit    = grid.ErrInputLimit
	ErrResourceLimit = grid.ErrResourceLimit
)

type DAGMetrics struct {
	Columns, Crossings, Bends, GridEdges int
}

func (a DAGMetrics) less(b DAGMetrics) bool {
	if a.Columns != b.Columns {
		return a.Columns < b.Columns
	}
	if a.Crossings != b.Crossings {
		return a.Crossings < b.Crossings
	}
	if a.Bends != b.Bends {
		return a.Bends < b.Bends
	}
	return a.GridEdges < b.GridEdges
}

type dagPlan struct {
	input       Input
	widths      map[string]int
	index       map[string]int
	incoming    [][]int
	outgoing    [][]int
	ranks       []int
	minimumRows int
}

func Prepare(ctx context.Context, input Input) (dagPlan, error) {
	if len(input.Nodes) > limits.Nodes || len(input.Edges) > limits.DirectedEdges {
		return dagPlan{}, ErrInputLimit
	}
	if len(input.Nodes) == 0 || input.Rows < 0 {
		return dagPlan{}, fmt.Errorf("%w: DAG requires at least one node and a nonnegative height", ErrInvalidInput)
	}
	g := graph.Graph{Nodes: make([]string, len(input.Nodes)), Edges: make([]graph.Edge, len(input.Edges))}
	for i, node := range input.Nodes {
		g.Nodes[i] = node.ID
	}
	for i, edge := range input.Edges {
		g.Edges[i] = graph.Edge{From: edge.U, To: edge.V}
	}
	g, order, err := graph.ReduceAcyclic(ctx, g)
	if err != nil {
		switch {
		case errors.Is(err, graph.ErrReductionLimit):
			return dagPlan{}, fmt.Errorf("%w: %v", ErrResourceLimit, err)
		case ctx.Err() != nil:
			return dagPlan{}, ctx.Err()
		default:
			return dagPlan{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
	}
	if len(g.Edges) > limits.LayoutEdges {
		return dagPlan{}, ErrInputLimit
	}
	input.Nodes = slices.Clone(input.Nodes)
	slices.SortFunc(input.Nodes, func(a, b Node) int { return order[a.ID] - order[b.ID] })
	input.Edges = make([]Edge, len(g.Edges))
	n := len(input.Nodes)
	plan := dagPlan{index: order, incoming: make([][]int, n), outgoing: make([][]int, n), ranks: make([]int, n), minimumRows: 1}
	for id, fixed := range input.FixedPositions {
		if fixed.Y == math.MaxInt {
			return dagPlan{}, fmt.Errorf("%w: fixed row for %q is too large", ErrInvalidInput, id)
		}
		plan.minimumRows = max(plan.minimumRows, fixed.Y+1)
	}
	for i, e := range g.Edges {
		input.Edges[i] = Edge{U: e.From, V: e.To}
		u, v := order[e.From], order[e.To]
		plan.outgoing[u] = append(plan.outgoing[u], i)
		plan.incoming[v] = append(plan.incoming[v], i)
	}
	for i, edges := range plan.outgoing {
		for _, edge := range edges {
			v := order[input.Edges[edge].V]
			plan.ranks[v] = max(plan.ranks[v], plan.ranks[i]+1)
		}
	}
	validation := input
	validation.Rows = max(input.Rows, plan.minimumRows)
	plan.widths, err = grid.ValidateNodes(validation)
	if err != nil {
		return dagPlan{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	plan.input = input
	return plan, nil
}

type dagCandidate struct {
	layout           Layout
	score            DAGMetrics
	canvas, occupied int
	top              int
	edgeCrowding     bool
}

func (a dagCandidate) betterThan(b dagCandidate) bool {
	if b.canvas == 0 || a.edgeCrowding != b.edgeCrowding {
		return b.canvas == 0 || !a.edgeCrowding
	}
	return a.score.less(b.score)
}

// BuildPreferredDAGView lays out a DAG with exact transitive reduction and
// uses the shared height policy to retain the lowest feasible fallback found.
func BuildPreferred(ctx context.Context, input Input, preference RowPreference) (Result, int, error) {
	if err := grid.ValidateRowPreference(preference); err != nil {
		return Result{}, 0, err
	}
	plan, err := Prepare(ctx, input)
	if err != nil {
		return Result{}, 0, err
	}
	routing := &searchBudget{Context: ctx, Remaining: 2_000_000}
	var best dagCandidate
	var target int
	if len(input.FixedPositions) == 0 && len(input.Nodes) > 1 {
		parts := plan.components()
		if len(parts) > 1 {
			best, target, err = plan.solveComponents(ctx, parts, preference, routing)
		}
	}
	if best.canvas == 0 && (err == nil || grid.IsRowSearchFailure(err)) {
		best, target, err = plan.solve(ctx, preference, routing)
	}
	if err != nil {
		if errors.Is(err, ErrResourceLimit) && ctx.Err() == nil {
			err = fmt.Errorf("%w: no complete DAG route within the search budget and %d output grid edges", ErrResourceLimit, limits.GridEdges)
		}
		return Result{}, target, err
	}
	best = plan.improveDAG(ctx, best)
	if err := ctx.Err(); err != nil {
		return Result{}, target, err
	}
	return Result{Input: plan.input, Layout: best.layout, Rows: best.canvas, Columns: best.score.Columns}, target, nil
}

func (plan dagPlan) solve(ctx context.Context, preference RowPreference, routing *searchBudget) (dagCandidate, int, error) {
	channels, channelErr := plan.makeChannels(ctx, plan.layers())
	var constructive []dagCandidate
	if channelErr == nil {
		constructive = append(constructive, normalizeDAG(channels))
	}
	if ctx.Err() != nil {
		return dagCandidate{}, 0, ctx.Err()
	}
	requested := plan.input.Rows
	if requested == 0 {
		requested = preference.Target
	}
	atHeight := func(rows int) (dagCandidate, error) {
		if rows < plan.minimumRows {
			return dagCandidate{}, ErrNoLayoutFound
		}
		best, err := plan.compact(ctx, rows, routing)
		if err != nil && !grid.IsRowSearchFailure(err) {
			return dagCandidate{}, err
		}
		fanout, fanoutErr := plan.makeSharedFanout(ctx, rows)
		if fanoutErr == nil && fanout.betterThan(best) {
			best = fanout
		}
		for _, candidate := range constructive {
			if candidate.canvas <= rows && candidate.betterThan(best) {
				best = candidate
			}
		}
		if best.canvas == 0 {
			return best, err
		}
		best.canvas = rows
		return best, nil
	}
	baseline := func() (dagCandidate, error) {
		if plan.minimumRows > requested {
			candidate, err := atHeight(plan.minimumRows)
			if err == nil || !grid.IsRowSearchFailure(err) {
				return candidate, err
			}
		}
		consider := func(candidate dagCandidate, err error) {
			if err == nil {
				candidate = normalizeDAG(candidate)
				for _, prior := range constructive {
					if prior.canvas <= candidate.canvas && !candidate.betterThan(prior) {
						return
					}
				}
				constructive = append(constructive, candidate)
			} else if errors.Is(err, ErrResourceLimit) {
				channelErr = errors.Join(channelErr, err)
			}
		}
		if len(plan.input.FixedPositions) == 0 {
			if len(plan.ranks) <= 2000 {
				for _, batch := range []int{min(16, max(1, requested/4)), min(4, max(1, requested/8))} {
					consider(plan.makeChannels(ctx, plan.frontierLayers(batch)))
				}
			}
			consider(plan.makeFanoutChain(ctx))
			order := make([]int, len(plan.ranks))
			considerCorridor := func() {
				candidate, err := plan.makeCorridor(ctx, order, false)
				consider(candidate, err)
				if err == nil && candidate.edgeCrowding {
					consider(plan.makeCorridor(ctx, order, true))
				}
			}
			for i := range order {
				order[i] = i
			}
			considerCorridor()
			for i, batch := range plan.frontierLayers(1) {
				order[i] = batch[0]
			}
			considerCorridor()
		}
		if ctx.Err() != nil {
			return dagCandidate{}, ctx.Err()
		}
		var best dagCandidate
		for _, candidate := range constructive {
			if preferDAGFallback(candidate, best, requested) {
				best = candidate
			}
		}
		if best.canvas != 0 {
			return best, nil
		}
		return dagCandidate{}, channelErr
	}
	requiredRows := func(candidate dagCandidate) int {
		if len(plan.input.FixedPositions) != 0 {
			return candidate.top + candidate.occupied
		}
		return candidate.occupied
	}
	best, target, err := grid.SolvePreferredRows(plan.input.Rows, preference, grid.RowSearch[dagCandidate]{
		Probe: atHeight, Baseline: baseline, RequiredRows: requiredRows,
		AcceptFallback: func(rows int, candidate, baseline dagCandidate) bool {
			return baseline.canvas == 0 || baseline.edgeCrowding || rows <= requested || !candidate.edgeCrowding
		},
	})
	if err == nil && best.canvas != target {
		if len(plan.input.FixedPositions) == 0 {
			best = normalizeDAG(best)
			best.canvas = max(target, best.canvas)
		} else {
			best.canvas = max(target, best.top+best.occupied)
		}
	}
	return best, target, err
}

func preferDAGFallback(candidate, best dagCandidate, requested int) bool {
	if best.canvas == 0 {
		return true
	}
	if (candidate.canvas <= requested) != (best.canvas <= requested) {
		return candidate.canvas <= requested
	}
	if candidate.canvas <= requested || candidate.canvas == best.canvas || candidate.edgeCrowding != best.edgeCrowding {
		return candidate.betterThan(best)
	}
	return candidate.canvas < best.canvas
}

func (p dagPlan) Input() Input { return p.input }

func (p dagPlan) Validate(ctx context.Context, rows int, result Layout) (DAGMetrics, error) {
	candidate, err := p.validateCandidate(ctx, rows, result)
	return candidate.score, err
}
