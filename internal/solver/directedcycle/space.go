package directedcycle

import (
	"context"
	"maps"
	"slices"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/packing"
)

// Pack movable components against routed geometry at the existing width.
func (p plan) packCycleSpace(ctx context.Context, view Result) Result {
	if packed, ok := p.tryPackCycleSpace(ctx, view, false); ok {
		return packed
	}
	if packed, ok := p.tryPackCycleSpace(ctx, view, true); ok {
		return packed
	}
	return view
}

func (p plan) tryPackCycleSpace(ctx context.Context, view Result, isolatedOnly bool) (Result, bool) {
	if len(p.components) == 0 || view.Rows > 4096 || view.Columns > 1<<16 {
		return view, false
	}
	result := view.Layout
	pieces := p.cyclePieces(result)
	largest := 0
	for _, nodes := range p.components {
		largest = max(largest, len(nodes))
	}
	occupied := make([][]packing.Span, view.Rows+1)
	type movableBlock struct {
		piece routedPiece
		shape [][]packing.Span
	}
	var movable []movableBlock
	top, bottom := view.Rows, 0
	rowGap := min(view.Rows, max(0, p.input.RowGap-1))
	colGap := min(view.Columns, max(0, p.input.ColumnGap-1))
	reserve := func(y int, span packing.Span) {
		for row := max(0, y-rowGap); row <= min(view.Rows, y+rowGap); row++ {
			occupied[row] = append(occupied[row], packing.Span{Left: span.Left - colGap, Right: span.Right + colGap})
		}
	}
	for _, piece := range pieces {
		isolated := len(piece.edges) == 0
		small := len(piece.nodes) <= largest/4 && piece.height <= view.Rows/2
		if isolated || !isolatedOnly && small {
			movable = append(movable, movableBlock{piece, routedPieceFootprint(piece)})
			continue
		}
		top, bottom = min(top, piece.top), max(bottom, piece.top+piece.height)
		// Preserve the holes between nodes and individual wire segments.
		for _, id := range piece.nodes {
			at := result.Positions[id]
			for y := at.Y; y <= at.Y+1; y++ {
				reserve(y, packing.Span{Left: at.X, Right: at.X + result.Widths[id]})
			}
		}
		for _, i := range piece.edges {
			for _, edge := range result.Lines[i].S {
				for _, point := range edge {
					occupied[point.Y] = append(occupied[point.Y], packing.Span{Left: point.X, Right: point.X})
				}
			}
		}
	}
	if len(movable) == 0 {
		return view, false
	}
	slices.SortStableFunc(movable, func(a, b movableBlock) int {
		if a.piece.width != b.piece.width {
			return b.piece.width - a.piece.width
		}
		return b.piece.height - a.piece.height
	})
	// First keep the movable blocks within the central half of the drawing.
	// Try both size orders within the available width.
	for _, narrowFirst := range []bool{false, true} {
		if narrowFirst {
			slices.Reverse(movable)
		}
		margin := view.Rows / 4
		items := make([]packing.Item, len(movable))
		for i, block := range movable {
			first, last := max(top, margin), min(bottom, view.Rows-margin)
			if block.piece.height > last-first {
				first, last = top, bottom
			}
			items[i] = packing.Item{Rows: block.shape, Width: block.piece.width, Top: first, Bottom: last}
		}
		positions, status := packing.PackGrid(ctx, view.Columns, occupied, items, colGap, rowGap, 3_000_000)
		if status == packing.Canceled {
			return view, false
		}
		if status != packing.Placed {
			continue
		}
		result.Positions = maps.Clone(result.Positions)
		result.Lines = slices.Clone(result.Lines)
		right := 0
		for j, item := range movable {
			translateCyclePiece(result, item.piece, Point(positions[j]))
		}
		for id, at := range result.Positions {
			right = max(right, at.X+result.Widths[id])
		}
		for _, line := range result.Lines {
			for _, edge := range line.S {
				right = max(right, edge[0].X, edge[1].X)
			}
		}
		candidate := Result{Layout: result, Rows: view.Rows, Columns: right}
		if _, err := p.validate(ctx, candidate.Layout, candidate.Rows, candidate.Columns); err == nil {
			return candidate, true
		}
		return view, false
	}
	return view, false
}

func routedPieceFootprint(piece routedPiece) [][]packing.Span {
	return grid.RowEnvelope(piece.result.Positions, piece.result.Widths, piece.nodes, piece.edges, piece.localEdges,
		piece.left, piece.top, piece.height, func(i int) []GridEdge { return piece.result.Lines[i].S })
}

func translateCyclePiece(result Layout, piece routedPiece, at Point) {
	move := func(p Point) Point { return Point{X: p.X + at.X - piece.left, Y: p.Y + at.Y - piece.top} }
	for _, id := range piece.nodes {
		result.Positions[id] = move(result.Positions[id])
	}
	for _, i := range piece.edges {
		line := &result.Lines[i]
		line.A, line.B = move(line.A), move(line.B)
		line.S = slices.Clone(line.S)
		for j, edge := range line.S {
			line.S[j] = GridEdge{move(edge[0]), move(edge[1])}
		}
	}
}
