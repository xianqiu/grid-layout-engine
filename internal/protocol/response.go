package protocol

import (
	"encoding/json"
	"io"

	"grid-layout-engine/internal/layout"
)

type TreeResponse struct {
	LayoutType     string `json:"layoutType"`
	TargetRowCount int    `json:"targetRowCount"`
	layout.TreeView
	Warnings []layout.Warning `json:"warnings,omitempty"`
}

type GraphResponse[T any] struct {
	LayoutType     string           `json:"layoutType"`
	TargetRowCount int              `json:"targetRowCount"`
	Layout         T                `json:"layout"`
	Warnings       []layout.Warning `json:"warnings,omitempty"`
}

// Write preserves the tree envelope with rootId and tree at the top level.
func Write(out io.Writer, result layout.Result) error {
	enc := json.NewEncoder(out)
	if tree, ok := result.View.(layout.TreeView); ok {
		return enc.Encode(TreeResponse{LayoutType: result.Kind, TargetRowCount: result.TargetRows, TreeView: tree, Warnings: result.Warnings})
	}
	return enc.Encode(GraphResponse[layout.View]{LayoutType: result.Kind, TargetRowCount: result.TargetRows, Layout: result.View, Warnings: result.Warnings})
}
