// Package protocol defines the grid CLI wire format and request validation.
package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/layout"
	"grid-layout-engine/internal/limits"
)

type DirectedEdge struct {
	SourceNodeID string `json:"sourceNodeId"`
	TargetNodeID string `json:"targetNodeId"`
}

type RequestedNode struct {
	ID       string          `json:"id"`
	Width    json.RawMessage `json:"width"`
	MinWidth json.RawMessage `json:"minWidth"`
}

type Request struct {
	LayoutType     *string         `json:"layoutType"`
	RowCount       *int            `json:"rowCount"`
	RowPreference  *rowPreference  `json:"rowPreference"`
	Nodes          []RequestedNode `json:"nodes"`
	Edges          []DirectedEdge  `json:"edges"`
	ColumnGap      *int            `json:"columnGap"`
	RowGap         *int            `json:"rowGap"`
	FixedPositions fixedPositions  `json:"fixedPositions"`
}

func Read(in io.Reader) (Request, error) {
	return decodeRequest(in, limits.RequestBytes)
}

func decodeRequest(in io.Reader, maxBytes int64) (Request, error) {
	reader := &io.LimitedReader{R: in, N: maxBytes + 1}
	decoder := json.NewDecoder(reader)
	var req Request
	err := decoder.Decode(&req)
	if reader.N == 0 {
		return Request{}, fmt.Errorf("%w: JSON exceeds %d bytes", grid.ErrInputLimit, maxBytes)
	}
	if err != nil {
		return Request{}, fmt.Errorf("decode input: %w", err)
	}
	err = decoder.Decode(new(any))
	if reader.N == 0 {
		return Request{}, fmt.Errorf("%w: JSON exceeds %d bytes", grid.ErrInputLimit, maxBytes)
	}
	if err != io.EOF {
		return Request{}, errors.New("expected exactly one JSON object")
	}
	if req.Nodes == nil || req.Edges == nil {
		return Request{}, errors.New("nodes and edges are required")
	}
	if req.RowGap == nil {
		gap := 1
		req.RowGap = &gap
	}
	if req.ColumnGap == nil {
		gap := 1
		req.ColumnGap = &gap
	}
	return req, nil
}

// Prepare decodes explicit constraints. The selected solver validates graph semantics.
func (req Request) Prepare() (layout.Job, error) {
	if req.RowGap == nil || req.ColumnGap == nil || req.Edges == nil {
		return layout.Job{}, errors.New("request must be decoded with protocol.Read")
	}
	if req.LayoutType == nil {
		return layout.Job{}, errors.New("layoutType is required")
	}
	if len(req.Nodes) > limits.Nodes || len(req.Edges) > limits.DirectedEdges || len(req.FixedPositions) > limits.Nodes {
		return layout.Job{}, fmt.Errorf("%w: maximum %d nodes, %d fixed positions and %d directed edges", grid.ErrInputLimit, limits.Nodes, limits.Nodes, limits.DirectedEdges)
	}
	input := grid.Input{
		Nodes: make([]grid.Node, 0, len(req.Nodes)), RowGap: *req.RowGap, ColumnGap: *req.ColumnGap,
		FixedPositions: make(map[string]grid.Point, len(req.FixedPositions)),
	}
	if req.RowCount != nil {
		if *req.RowCount < 1 {
			return layout.Job{}, fmt.Errorf("rowCount must be positive")
		}
		input.Rows = *req.RowCount
	}
	for id, p := range req.FixedPositions {
		if len(p) != 2 || p[0] == nil || p[1] == nil {
			return layout.Job{}, fmt.Errorf("fixed position for %q must contain two integers [column, row]", id)
		}
		input.FixedPositions[id] = grid.Point{X: *p[0], Y: *p[1]}
	}
	input.Edges = make([]grid.Edge, 0, len(req.Edges))
	for _, node := range req.Nodes {
		if node.Width != nil && node.MinWidth != nil {
			return layout.Job{}, fmt.Errorf("node %q cannot specify both width and minWidth", node.ID)
		}
		spec := grid.Node{ID: node.ID}
		field, value, target := "width", node.Width, &spec.Width
		if node.MinWidth != nil {
			field, value, target = "minWidth", node.MinWidth, &spec.MinWidth
		}
		if value != nil && (json.Unmarshal(value, target) != nil || *target < 1) {
			return layout.Job{}, fmt.Errorf("node %q %s must be a positive integer", node.ID, field)
		}
		input.Nodes = append(input.Nodes, spec)
	}
	for _, edge := range req.Edges {
		input.Edges = append(input.Edges, grid.Edge{U: edge.SourceNodeID, V: edge.TargetNodeID})
	}
	preference := grid.DefaultRowPreference()
	if req.RowPreference != nil {
		preference = grid.RowPreference(*req.RowPreference)
	}
	return layout.Job{Kind: *req.LayoutType, Input: input, Preference: preference}, nil
}
