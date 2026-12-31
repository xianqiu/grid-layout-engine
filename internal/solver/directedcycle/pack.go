package directedcycle

import (
	"context"
	"slices"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
	"grid-layout-engine/internal/limits"
)

type routedPiece struct {
	nodes         []string
	edges         []int
	result        Layout
	localEdges    bool
	left, top     int
	width, height int
}

func (p plan) packCycleComponents(ctx context.Context, view Result) (Result, error) {
	result := view.Layout
	pieces := p.cyclePieces(result)
	height := view.Rows
	// A row skyline keeps packing work bounded for ordinary preview scales.
	if height < 1 || height > 4096 {
		return view, nil
	}
	alternative := slices.Clone(pieces)
	candidates := [][]routedPiece{pieces}
	if p.packCyclePiecesInPlace(ctx, alternative, height, false) {
		candidates = append(candidates, alternative)
	}
	if len(p.components) > 1 {
		straight := slices.Clone(pieces)
		if p.packCyclePiecesInPlace(ctx, straight, height, true) {
			candidates = append(candidates, straight)
		}
	}
	if err := ctx.Err(); err != nil {
		return view, err
	}
	best := view
	bestScore, err := p.validate(ctx, view.Layout, view.Rows, view.Columns)
	if err != nil {
		return view, err
	}
	bestCrowding := grid.RowCrowding(result.Positions, height)
	for _, shape := range candidates {
		for _, center := range []bool{true, false} {
			packed, columns := packCyclePieces(ctx, shape, height, view.Columns, p.input, center)
			if columns == 0 {
				continue
			}
			candidate := Result{Layout: packed, Rows: view.Rows, Columns: columns}
			crowding := grid.RowCrowding(packed.Positions, height)
			if !betterCyclePacking(crowding, gridroute.Metrics{Columns: columns}, bestCrowding, bestScore) {
				continue
			}
			if score, err := p.validate(ctx, candidate.Layout, candidate.Rows, candidate.Columns); err == nil &&
				betterCyclePacking(crowding, score, bestCrowding, bestScore) {
				best, bestScore, bestCrowding = candidate, score, crowding
			}
		}
	}
	best = p.packCycleSpace(ctx, best)
	return p.compactCycleColumns(ctx, best), ctx.Err()
}

func (p plan) cyclePieces(result Layout) []routedPiece {
	pieces := make([]routedPiece, 0, len(p.components)+len(p.isolated))
	owners := make(map[string]int, len(p.order))
	for _, nodes := range p.components {
		for _, id := range nodes {
			owners[id] = len(pieces)
		}
		pieces = append(pieces, routedPiece{nodes: nodes, result: result})
	}
	for i, edge := range p.input.Edges {
		j := owners[edge.U]
		pieces[j].edges = append(pieces[j].edges, i)
	}
	for _, id := range p.isolated {
		pieces = append(pieces, routedPiece{nodes: []string{id}, result: result})
	}
	for i := range pieces {
		pieces[i].measure()
	}
	return pieces
}

func (piece *routedPiece) measure() {
	piece.left, piece.top, piece.width, piece.height = grid.Bounds(piece.result.Positions, piece.result.Widths,
		piece.nodes, piece.edges, piece.localEdges, func(i int) []GridEdge { return piece.result.Lines[i].S })
}

func packCyclePieces(ctx context.Context, pieces []routedPiece, height, limit int, input Input, center bool) (Layout, int) {
	ordered := slices.Clone(pieces)
	slices.SortStableFunc(ordered, func(a, b routedPiece) int {
		if a.width != b.width {
			return b.width - a.width
		}
		return b.height - a.height
	})
	skyline := make([]int, height)
	result := Layout{Positions: make(map[string]Point, len(input.Nodes)), Widths: make(map[string]int, len(input.Nodes)), Lines: make([]Line, len(input.Edges))}
	right := 0
	work, segments := 4_000_000, 0
	// Keep space for node spacing and for independent boundary wires.
	rowGap, colGap := min(height, max(1, input.RowGap)), max(1, input.ColumnGap)
	for _, piece := range ordered {
		if ctx.Err() != nil {
			return Layout{}, 0
		}
		x, y := limit, 0
		for row := 0; row <= height-piece.height; row++ {
			work -= piece.height
			if work < 0 {
				return Layout{}, 0
			}
			left := 0
			for _, end := range skyline[row : row+piece.height] {
				left = max(left, end)
			}
			if left < x || center && left == x && abs(2*row+piece.height-height) < abs(2*y+piece.height-height) {
				x, y = left, row
			}
		}
		if piece.width > limit-x || x == limit {
			return Layout{}, 0
		}
		right = max(right, x+piece.width)
		start, end := max(0, y-rowGap), min(height, y+piece.height+rowGap)
		for row := start; row < end; row++ {
			skyline[row] = max(skyline[row], x+piece.width+min(colGap, limit-x-piece.width))
		}
		offset := Point{X: x - piece.left, Y: y - piece.top}
		translate := func(p Point) Point { return Point{X: p.X + offset.X, Y: p.Y + offset.Y} }
		for _, id := range piece.nodes {
			result.Positions[id] = translate(piece.result.Positions[id])
			result.Widths[id] = piece.result.Widths[id]
		}
		for j, i := range piece.edges {
			index := i
			if piece.localEdges {
				index = j
			}
			line := piece.result.Lines[index]
			segments += len(line.S)
			if segments > limits.GridEdges {
				return Layout{}, 0
			}
			translated := Line{A: translate(line.A), B: translate(line.B), S: make([]GridEdge, len(line.S))}
			for k, e := range line.S {
				translated.S[k] = GridEdge{translate(e[0]), translate(e[1])}
			}
			result.Lines[i] = translated
		}
	}
	return result, right
}

// Place SCC blocks in dependency ranks. Inside a rank, unrelated blocks
// can stack, and members of each SCC can occupy multiple rows and columns.
func (p plan) packCyclePiecesInPlace(ctx context.Context, pieces []routedPiece, height int, straight bool) bool {
	budget := &gridroute.Budget{Context: ctx, Remaining: 1_000_000}
	changed := false
	for i := range pieces {
		piece := &pieces[i]
		if len(piece.nodes) < 3 || height < 4 || budget.Exhausted() {
			continue
		}
		input := Input{Rows: height, RowGap: p.input.RowGap, ColumnGap: p.input.ColumnGap}
		widths := make(map[string]int, len(piece.nodes))
		for _, id := range piece.nodes {
			input.Nodes = append(input.Nodes, Node{ID: id, MinWidth: piece.result.Widths[id]})
			widths[id] = piece.result.Widths[id]
		}
		rank := make(map[int]int)
		out := make(map[int][]int)
		for _, i := range piece.edges {
			edge := p.input.Edges[i]
			input.Edges = append(input.Edges, edge)
			u, v := p.groupOf[edge.U], p.groupOf[edge.V]
			if u != v {
				out[u] = append(out[u], v)
			}
		}
		var levels [][]int
		for _, id := range piece.nodes {
			group := p.groupOf[id]
			if p.groups[group][0] != id {
				continue
			}
			level := rank[group]
			for _, next := range out[group] {
				rank[next] = max(rank[next], level+1)
			}
			for len(levels) <= level {
				levels = append(levels, nil)
			}
			levels[level] = append(levels[level], group)
		}
		degree := make(map[string]int)
		for _, edge := range input.Edges {
			degree[edge.U]++
			degree[edge.V]++
		}
		var priority []int
		for i, edge := range input.Edges {
			if max(degree[edge.U], degree[edge.V]) > 8 {
				priority = append(priority, i)
			}
		}
		slices.SortStableFunc(priority, func(a, b int) int {
			e, f := input.Edges[a], input.Edges[b]
			return max(degree[f.U], degree[f.V]) - max(degree[e.U], degree[e.V])
		})
		priority = priority[:min(128, len(priority))]
		bestScore := gridroute.Metrics{Columns: piece.width}
		bestCrowding := cyclePieceCrowding(*piece, height)
		type placementOption struct {
			clearance int
			stagger   int
			fold      bool
		}
		options := []placementOption{{1, 1, true}, {1, 2, true}, {1, 1, false}, {1, 2, false}, {1, 0, false}, {2, 1, true}, {2, 2, true}, {2, 1, false}, {2, 2, false}, {2, 0, false}, {4, 0, false}, {8, 0, false}}
		if straight {
			options = []placementOption{{8, 0, false}, {4, 0, false}, {2, 0, false}}
		}
		pieceBudget := 540_000
		for _, option := range options {
			// Limit the cost of one hard component so others can still pack.
			allowance := min(180_000, budget.Remaining, pieceBudget)
			if allowance == 0 {
				break
			}
			trial := &gridroute.Budget{Context: ctx, Remaining: allowance}
			place, ok := p.placeCycleRanks(input, levels, widths, piece.width, option.clearance, option.stagger, option.fold, straight)
			if !ok {
				continue
			}
			lines, ok := gridroute.RouteFixed(ctx, input.Rows, place.right, input.Nodes, input.Edges, place.positions,
				place.widths, trial, priority, []Line(nil), true, nil)
			if !ok && !trial.Exhausted() {
				lines, ok = gridroute.RetryFixed(ctx, input.Rows, place.right, input.Nodes, input.Edges, place.positions,
					place.widths, trial, []Line(nil), true, 5)
			}
			candidate := Layout{Positions: place.positions, Widths: place.widths, Lines: lines}
			spent := allowance - trial.Remaining
			budget.Spend(spent)
			pieceBudget -= spent
			if !ok {
				continue
			}
			score, err := validateLayout(ctx, input, candidate, input.Rows, true, widths)
			if err != nil {
				continue
			}
			next := *piece
			next.result, next.localEdges = candidate, true
			next.measure()
			score.Columns = next.width
			crowding := cyclePieceCrowding(next, height)
			if next.height <= height && (straight && next.width < piece.width ||
				!straight && betterCyclePacking(crowding, score, bestCrowding, bestScore)) {
				bestScore, bestCrowding = score, crowding
				*piece = next
				changed = true
			}
		}
	}
	return changed
}

func (p plan) placeCycleRanks(input Input, levels [][]int, widths map[string]int, limit, clearance, stagger int, fold, straight bool) (nodePlacement, bool) {
	if input.RowGap >= input.Rows-2 || input.ColumnGap >= limit {
		return nodePlacement{}, false
	}
	rowStep := max(clearance, input.RowGap+1)
	colGap := max(clearance, input.ColumnGap)
	available := input.Rows - 2
	// Leave a margin above and below each rank for crossing and returning wires.
	positions := make(map[string]Point, len(widths))
	x := colGap
	for level, groups := range levels {
		colWidth, y := 0, 1
		for _, group := range groups {
			ids := p.groups[group]
			perColumn := min(len(ids), 1+(available-1)/rowStep)
			blockHeight := 1 + (perColumn-1)*rowStep
			if y+blockHeight > available+1 {
				if colGap > limit-x-colWidth {
					return nodePlacement{}, false
				}
				x += colWidth + colGap
				colWidth, y = 0, 1
			}
			blockWidth := 0
			for at := 0; at < len(ids); at += perColumn {
				column := ids[at:min(at+perColumn, len(ids))]
				w := 0
				for j, id := range column {
					w = max(w, widths[id])
					if widths[id] >= limit-x-blockWidth {
						return nodePlacement{}, false
					}
					rowIndex := j
					if fold && (at/perColumn)%2 == 1 {
						rowIndex = perColumn - 1 - j
					}
					row := y + rowIndex*rowStep
					if !straight && len(groups) == 1 {
						row += (available - blockHeight) / 2
						if stagger != 0 && len(ids) == 1 {
							offset := min(stagger, (available-1)/2)
							row += (gridroute.BandRow(level, 3) - 1) * offset
						}
					}
					positions[id] = Point{X: x + blockWidth, Y: row}
				}
				blockWidth += w
				if at+perColumn < len(ids) {
					if colGap > limit-x-blockWidth {
						return nodePlacement{}, false
					}
					blockWidth += colGap
				}
			}
			colWidth = max(colWidth, blockWidth)
			y += blockHeight + rowStep - 1
		}
		groupGap := colGap
		if !straight && len(groups) == 1 && len(p.groups[groups[0]]) == 1 && level+1 < len(levels) &&
			len(levels[level+1]) == 1 && len(p.groups[levels[level+1][0]]) == 1 {
			groupGap = max(1, input.ColumnGap)
		}
		if groupGap > limit-x-colWidth {
			return nodePlacement{}, false
		}
		x += colWidth + groupGap
	}
	if x >= limit {
		return nodePlacement{}, false
	}
	return nodePlacement{positions: positions, widths: widths, right: x}, true
}

func betterCyclePacking(crowding int, score gridroute.Metrics, bestCrowding int, bestScore gridroute.Metrics) bool {
	if (crowding == 0) != (bestCrowding == 0) {
		return crowding == 0
	}
	return less(score, bestScore) || score == bestScore && crowding < bestCrowding
}

func cyclePieceCrowding(piece routedPiece, height int) int {
	points := make([]Point, 0, len(piece.nodes))
	for _, id := range piece.nodes {
		points = append(points, piece.result.Positions[id])
	}
	return grid.PointCrowding(points, height)
}

type nodePlacement struct {
	positions map[string]Point
	widths    map[string]int
	right     int
}
