package undirected

import (
	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/packing"
)

type block struct {
	nodes         []string
	edges         []int
	result        grid.Layout
	left, top     int
	width, height int
}

func (b *block) measure() {
	b.left, b.top, b.width, b.height = grid.Bounds(b.result.Positions, b.result.Widths, b.nodes, b.edges, false, b.segments)
}

func (b block) footprint() [][]packing.Span {
	return grid.RowEnvelope(b.result.Positions, b.result.Widths, b.nodes, b.edges, true, b.left, b.top, b.height, b.segments)
}

func (b block) segments(i int) []grid.GridEdge { return b.result.Lines[i].S }
