package protocol

import (
	"encoding/json"
	"fmt"

	"grid-layout-engine/internal/layout"
)

// DecodeTreeResponse checks the CLI envelope.
func DecodeTreeResponse(job layout.Job, data []byte) (layout.TreeView, error) {
	var r TreeResponse
	if err := json.Unmarshal(data, &r); err != nil {
		return layout.TreeView{}, err
	}
	if r.RootID == "" || r.Tree == nil || r.Layout.Groups == nil || r.Layout.Branches == nil {
		return layout.TreeView{}, fmt.Errorf("incomplete tree response")
	}
	return r.TreeView, validateResponse(job, data, r.LayoutType, r.TargetRowCount, r.Layout.Rows, r.Warnings)
}

// DecodeGraphResponse reads the common grid fields and optional cycle groups.
func DecodeGraphResponse(job layout.Job, data []byte) (layout.DirectedCycleView, error) {
	var r GraphResponse[layout.DirectedCycleView]
	if err := json.Unmarshal(data, &r); err != nil {
		return layout.DirectedCycleView{}, err
	}
	if r.Layout.Edges == nil || job.Kind == "directed-cycle" && r.Layout.CycleGroups == nil {
		return layout.DirectedCycleView{}, fmt.Errorf("incomplete graph response")
	}
	return r.Layout, validateResponse(job, data, r.LayoutType, r.TargetRowCount, r.Layout.Rows, r.Warnings)
}

func validateResponse(job layout.Job, data []byte, kind string, target, actual int, warnings []layout.Warning) error {
	if kind != job.Kind || target != job.TargetRows() || actual < 1 {
		return fmt.Errorf("expected %s targeting %d rows, got %q targeting %d with %d rows", job.Kind, job.TargetRows(), kind, target, actual)
	}
	fallback := false
	for _, w := range warnings {
		if w.Code == "" || w.Message == "" {
			return fmt.Errorf("incomplete layout warning")
		}
		if w.Code != "row_count_fallback" {
			continue
		}
		if fallback || w.Metric != "rowCount" || w.Recommended != target || w.Actual != actual {
			return fmt.Errorf("invalid row_count_fallback warning")
		}
		fallback = true
	}
	if fallback != (target != actual) {
		return fmt.Errorf("row_count_fallback inconsistent with target %d and actual %d", target, actual)
	}
	// Decoding into GridRect alone loses the distinction between zero and missing.
	var response struct {
		Layout struct {
			Nodes map[string]struct{ Row, Column *int }
		}
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return err
	}
	if len(response.Layout.Nodes) != len(job.Input.Nodes) {
		return fmt.Errorf("layout node count differs from input")
	}
	for _, n := range job.Input.Nodes {
		rect := response.Layout.Nodes[n.ID]
		if rect.Row == nil || rect.Column == nil {
			return fmt.Errorf("missing coordinates for node %q", n.ID)
		}
	}
	return nil
}
