package dag

import (
	"context"
	"math"
	"slices"
)

func (p dagPlan) layers() [][]int {
	layers := make([][]int, slices.Max(p.ranks)+1)
	for n, rank := range p.ranks {
		layers[rank] = append(layers[rank], n)
	}
	return layers
}

// Alternating barycenter sweeps reorder nodes toward their neighbors.
func (p dagPlan) orderLayers(layers [][]int) {
	positions, scores := make([]float64, len(p.ranks)), make([]float64, len(p.ranks))
	update := func(layer []int) {
		for i, n := range layer {
			positions[n] = (float64(i) + 0.5) / float64(len(layer))
		}
	}
	for _, layer := range layers {
		update(layer)
	}
	for pass := range 4 {
		for i := range layers {
			rank := i
			if pass%2 != 0 {
				rank = len(layers) - 1 - i
			}
			layer := layers[rank]
			for _, n := range layer {
				edges := p.incoming[n]
				if pass%2 != 0 {
					edges = p.outgoing[n]
				}
				scores[n] = positions[n]
				if len(edges) == 0 {
					continue
				}
				sum := 0.0
				for _, id := range edges {
					e := p.input.Edges[id]
					neighbor := e.U
					if pass%2 != 0 {
						neighbor = e.V
					}
					sum += positions[p.index[neighbor]]
				}
				scores[n] = sum / float64(len(edges))
			}
			slices.SortStableFunc(layer, func(a, b int) int {
				if scores[a] < scores[b] {
					return -1
				}
				if scores[a] > scores[b] {
					return 1
				}
				return 0
			})
			update(layer)
		}
	}
}

func (p dagPlan) compact(ctx context.Context, rows int, budget *searchBudget) (dagCandidate, error) {
	if budget.Exhausted() {
		return dagCandidate{}, ErrResourceLimit
	}
	natural := p.layers()
	ordered := p.layers()
	p.orderLayers(ordered)
	hasFixed := len(p.input.FixedPositions) != 0
	differentOrder := !hasFixed && !slices.EqualFunc(natural, ordered, slices.Equal[[]int])
	var best dagCandidate
	widened := false
	placedFixed := false
	retry := !hasFixed && len(p.ranks) <= 128
	var failedPlaces []nodePlacement
	try := func(place nodePlacement, ok bool) bool {
		if !ok || best.canvas != 0 && !best.edgeCrowding && place.right > best.score.Columns {
			return false
		}
		if !p.fitsCuts(place, rows, false) {
			if retry && p.fitsCuts(place, rows, true) {
				failedPlaces = append(failedPlaces, place)
			}
			return false
		}
		result, ok := p.routeCompact(ctx, rows, place, budget)
		if !ok {
			if retry {
				failedPlaces = append(failedPlaces, place)
			}
			return false
		}
		candidate, err := p.validateCandidate(ctx, rows, result)
		if err == nil && candidate.betterThan(best) {
			best = candidate
			return true
		}
		return false
	}
	type strategy struct {
		gap, padding       int
		reorder, growPorts bool
	}
	strategies := []strategy{
		{gap: 1, padding: 1},
		{gap: 1, padding: 1, reorder: true},
		{gap: 2, padding: 1, reorder: true},
		{gap: 4, padding: 1, reorder: true},
		{gap: 8, padding: 1, reorder: true, growPorts: true},
		{gap: 2, padding: 2, reorder: true},
	}
	seen := make(map[strategy]bool, len(strategies))
	for _, option := range strategies {
		option.gap = max(option.gap, p.input.ColumnGap)
		option.reorder = option.reorder && differentOrder
		option.padding = max(option.padding, p.input.RowGap)
		if hasFixed {
			option.padding = 0
		}
		if seen[option] {
			continue
		}
		seen[option] = true
		if !scan(budget, p.input) {
			break
		}
		widths := p.widths
		if option.growPorts {
			widths = p.channelWidths()
		}
		if hasFixed {
			place, ok := p.placeAroundFixed(rows, option.gap, widths)
			placedFixed = placedFixed || ok
			if try(place, ok) {
				widened = option.growPorts
			}
		} else {
			layers := natural
			if option.reorder {
				layers = ordered
			}
			if try(p.packLayers(rows, option.gap, option.padding, layers, widths)) {
				widened = option.growPorts
			}
		}
	}
	// Rows can separate adjacent anchored nodes even when the requested
	// horizontal gap could not fit between them.
	if hasFixed && !placedFixed && scan(budget, p.input) {
		try(p.placeAroundFixed(rows, 0, p.widths))
	}
	if best.canvas == 0 && !hasFixed && len(p.ranks) <= 2000 {
		lastBatch, lastGap := 0, 0
		for i, gap := range []int{2, 4, 4} {
			batch := max(1, rows/(2+2*i))
			gap = max(gap, p.input.ColumnGap)
			if batch == lastBatch && gap == lastGap {
				continue
			}
			lastBatch, lastGap = batch, gap
			if !scan(budget, p.input) {
				break
			}
			layers := p.frontierLayers(batch)
			p.orderLayers(layers)
			try(p.packLayers(rows, gap, 1, layers, p.widths))
		}
	}
	if !hasFixed && len(p.input.Edges) == len(p.input.Nodes)-1 {
		for gap := max(1, p.input.ColumnGap); gap <= max(2, p.input.ColumnGap); gap++ {
			if !scan(budget, p.input) {
				break
			}
			try(p.foldTreePlacement(rows, gap))
			if gap == math.MaxInt {
				break
			}
		}
	}
	if widened {
		// Keep a validated fallback while testing smaller port allocations.
		// Share the existing routing budget across the trial sizes.
		for _, spare := range []int{3, 5} {
			widths := p.compactPortWidths(spare)
			for _, gap := range []int{2, 4, 8} {
				if !scan(budget, p.input) {
					break
				}
				gap = max(gap, p.input.ColumnGap)
				if hasFixed {
					try(p.placeAroundFixed(rows, gap, widths))
				} else {
					try(p.packLayers(rows, gap, 1, ordered, widths))
				}
			}
		}
	}

	if best.canvas == 0 && retry && rows <= 64 {
		for _, option := range [][2]int{{2, 2}, {4, 2}, {6, 3}, {0, 2}} {
			if !scan(budget, p.input) {
				break
			}
			try(p.staggerDAG(rows, option[0], option[1]))
		}
	}
	if best.canvas == 0 && retry {
		extra := &searchBudget{Context: ctx, Remaining: min(120_000, budget.Remaining)}
		initial := extra.Remaining
		for _, place := range failedPlaces {
			if !scan(extra, p.input) {
				break
			}
			result, ok := p.retryDAGRouting(ctx, rows, place, extra)
			if !ok {
				continue
			}
			candidate, err := p.validateCandidate(ctx, rows, result)
			if err == nil && candidate.betterThan(best) {
				best = candidate
			}
		}
		budget.Spend(initial - extra.Remaining)
	}

	if ctx.Err() != nil {
		return dagCandidate{}, ctx.Err()
	}
	if best.canvas != 0 {
		return best, nil
	}
	if budget.Exhausted() {
		return best, ErrResourceLimit
	}
	return best, ErrNoLayoutFound
}

func (p dagPlan) packLayers(rows, gap, padding int, layers [][]int, widths map[string]int) (nodePlacement, bool) {
	placement := nodePlacement{positions: make(map[string]Point, len(p.ranks)), widths: widths}
	gap = max(p.input.ColumnGap, gap)
	step := 1 + min(rows-1, max(p.input.RowGap, padding))
	perColumn := 1 + (rows-1)/step
	for _, layer := range layers {
		for start := 0; start < len(layer); {
			end := start + min(perColumn, len(layer)-start)
			column := placement.right
			if column != 0 {
				if gap >= math.MaxInt-column {
					return nodePlacement{}, false
				}
				column += gap
			}
			top := (rows - 1 - (end-start-1)*step) / 2
			for i, n := range layer[start:end] {
				id := p.input.Nodes[n].ID
				if widths[id] > math.MaxInt-column {
					return nodePlacement{}, false
				}
				placement.positions[id] = Point{X: column, Y: top + i*step}
				placement.right = max(placement.right, column+widths[id])
			}
			start = end
		}
	}
	return placement, true
}

// A vertical cut needs a grid edge for each independent wire, or at least
// one per source when the routing strategy can share prefixes.
func (p dagPlan) fitsCuts(place nodePlacement, rows int, share bool) bool {
	if rows >= len(p.input.Edges) {
		return true
	}
	delta := make(map[int]int)
	farthest := make(map[string]int)
	for _, e := range p.input.Edges {
		left := place.positions[e.U].X + place.widths[e.U]
		right := place.positions[e.V].X
		if left > right {
			return false
		}
		if left < right {
			if share {
				farthest[e.U] = max(farthest[e.U], right)
				continue
			}
			delta[left]++
			delta[right]--
		}
	}
	for id, right := range farthest {
		delta[place.positions[id].X+place.widths[id]]++
		delta[right]--
	}
	cuts := make([]int, 0, len(delta))
	for x := range delta {
		cuts = append(cuts, x)
	}
	slices.Sort(cuts)
	active := 0
	for _, x := range cuts {
		active += delta[x]
		if active > rows+1 {
			return false
		}
	}
	return true
}

func (p dagPlan) placeAroundFixed(rows, gap int, widths map[string]int) (nodePlacement, bool) {
	place := nodePlacement{positions: make(map[string]Point, len(p.ranks)), widths: widths}
	latest := make([]int, len(p.ranks))
	for i := len(latest) - 1; i >= 0; i-- {
		node := p.input.Nodes[i]
		x := math.MaxInt - widths[node.ID]
		for _, j := range p.outgoing[i] {
			next := latest[p.index[p.input.Edges[j].V]]
			x = min(x, next-widths[node.ID]-min(gap, next))
		}
		if fixed, ok := p.input.FixedPositions[node.ID]; ok {
			if fixed.X > x || fixed.Y >= rows {
				return nodePlacement{}, false
			}
			x = fixed.X
			place.positions[node.ID] = fixed
			place.right = max(place.right, x+widths[node.ID])
		}
		if x < 0 {
			return nodePlacement{}, false
		}
		latest[i] = x
	}
	// Search rows around a predecessor when placing an unpinned node, then
	// advance past the nearest occupied rectangle that blocks it.
	for i, node := range p.input.Nodes {
		if _, ok := p.input.FixedPositions[node.ID]; ok {
			continue
		}
		x, y := 0, (rows-1)/2
		for _, j := range p.incoming[i] {
			id := p.input.Edges[j].U
			prev := place.positions[id]
			right := prev.X + widths[id]
			if right > math.MaxInt-gap {
				return nodePlacement{}, false
			}
			if right+gap > x {
				x, y = right+gap, prev.Y
			}
		}
		placed := false
		for x <= latest[i] && !placed {
			next := math.MaxInt
			for dy := 0; dy < min(rows, 64) && !placed; dy++ {
				for _, row := range []int{y - dy, y + dy} {
					if row < 0 || row >= rows {
						continue
					}
					rect := rectangle{Point{X: x, Y: row}, widths[node.ID]}
					conflict := false
					for id, point := range place.positions {
						old := rectangle{point, widths[id]}
						if conflicts(rect, old, p.input.ColumnGap, p.input.RowGap) {
							conflict = true
							right := point.X + widths[id]
							if right <= math.MaxInt-p.input.ColumnGap {
								next = min(next, right+p.input.ColumnGap)
							}
						}
					}
					if !conflict {
						place.positions[node.ID] = rect.Point
						place.right = max(place.right, x+rect.width)
						placed = true
						break
					}
				}
			}
			if next <= x || next == math.MaxInt {
				break
			}
			x = next
		}
		if !placed {
			return nodePlacement{}, false
		}
	}
	return place, true
}

// Each horizontal boundary offers width+1 vertical exits. The corners also
// offer horizontal exits, except on a fixed node at the left canvas edge.
func (p dagPlan) compactPortWidths(spare int) map[string]int {
	widths := p.channelWidths()
	for i, node := range p.input.Nodes {
		if node.Width != 0 || widths[node.ID] == p.widths[node.ID] {
			continue
		}
		extra := 6
		if pos, fixed := p.input.FixedPositions[node.ID]; fixed && pos.X == 0 {
			extra = 4
		}
		degree := len(p.incoming[i]) + len(p.outgoing[i])
		estimate := max(p.widths[node.ID], (degree-extra+1)/2+spare)
		widths[node.ID] = min(widths[node.ID], estimate)
	}
	return widths
}
