package layout

import (
	"fmt"

	"grid-layout-engine/internal/grid"
)

type WireMetrics struct {
	Columns, Crossings, Bends, GridEdges int
}

func gridView(input grid.Input, result grid.Layout, rows, columns int) GridView {
	view := GridView{Rows: rows, Columns: columns,
		Nodes: make(map[string]grid.GridRect, len(input.Nodes)), Edges: make([]GridWire, len(input.Edges))}
	for id, point := range result.Positions {
		view.Nodes[id] = grid.GridRect{Column: point.X, Row: point.Y, Width: result.Widths[id]}
	}
	for i, edge := range input.Edges {
		line := result.Lines[i]
		wire := GridWire{SourceNodeID: edge.U, TargetNodeID: edge.V, SourcePort: [2]int{line.A.X, line.A.Y},
			TargetPort: [2]int{line.B.X, line.B.Y}, GridEdges: make([][2][2]int, len(line.S))}
		for j, segment := range line.S {
			wire.GridEdges[j] = [2][2]int{{segment[0].X, segment[0].Y}, {segment[1].X, segment[1].Y}}
		}
		view.Edges[i] = wire
	}
	return view
}

func readGridView(input grid.Input, view GridView) (grid.Layout, error) {
	if view.Rows < 1 || len(view.Nodes) != len(input.Nodes) || len(view.Edges) != len(input.Edges) {
		return grid.Layout{}, fmt.Errorf("grid view must include all nodes and edges")
	}
	result := grid.Layout{
		Positions: make(map[string]grid.Point, len(view.Nodes)),
		Widths:    make(map[string]int, len(view.Nodes)),
		Lines:     make([]grid.Line, len(view.Edges)),
	}
	for _, spec := range input.Nodes {
		id := spec.ID
		node, exists := view.Nodes[id]
		if !exists {
			return grid.Layout{}, fmt.Errorf("missing node %q", id)
		}
		if node.Height < 0 || node.Height > 1 {
			return grid.Layout{}, fmt.Errorf("node %q must occupy one row", id)
		}
		result.Positions[id] = grid.Point{X: node.Column, Y: node.Row}
		result.Widths[id] = node.Width
	}
	indices := make(map[grid.Edge]int, len(input.Edges))
	for i, edge := range input.Edges {
		indices[edge] = i
	}
	for _, wire := range view.Edges {
		edge := grid.Edge{U: wire.SourceNodeID, V: wire.TargetNodeID}
		i, exists := indices[edge]
		if !exists {
			return grid.Layout{}, fmt.Errorf("unexpected or repeated edge %s → %s", edge.U, edge.V)
		}
		delete(indices, edge)
		line := grid.Line{
			A: grid.Point{X: wire.SourcePort[0], Y: wire.SourcePort[1]},
			B: grid.Point{X: wire.TargetPort[0], Y: wire.TargetPort[1]},
			S: make([]grid.GridEdge, len(wire.GridEdges)),
		}
		for j, segment := range wire.GridEdges {
			line.S[j] = grid.GridEdge{{X: segment[0][0], Y: segment[0][1]}, {X: segment[1][0], Y: segment[1][1]}}
		}
		result.Lines[i] = line
	}
	return result, nil
}
