package main

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"

	"grid-layout-engine/internal/layout"
	"grid-layout-engine/internal/protocol"
)

func TestTreeDepthWarning(t *testing.T) {
	var nodes []map[string]string
	var edges []protocol.DirectedEdge
	for i := range 13 {
		nodes = append(nodes, map[string]string{"id": strconv.Itoa(i)})
		if i > 0 {
			edges = append(edges, protocol.DirectedEdge{SourceNodeID: strconv.Itoa(i - 1), TargetNodeID: strconv.Itoa(i)})
		}
	}
	data, err := json.Marshal(map[string]any{"layoutType": "tree", "rowCount": 128, "nodes": nodes, "edges": edges})
	if err != nil {
		t.Fatal(err)
	}
	var result protocol.TreeResponse
	if err := json.Unmarshal(runLayoutJSON(t, data), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) != 1 {
		t.Fatalf("unexpected warnings: %+v", result.Warnings)
	}
	w := result.Warnings[0]
	if w.Code != "recommended_limit_exceeded" || w.Metric != "depth" || w.Actual != 13 || w.Recommended != 12 {
		t.Fatalf("unexpected warning: %+v", w)
	}
}

func TestTreeHeights(t *testing.T) {
	data, err := os.ReadFile("../../examples/tree.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, rows := range []int{1, 10, 15, 128} {
		t.Run(strconv.Itoa(rows), func(t *testing.T) {
			var input map[string]json.RawMessage
			if err := json.Unmarshal(data, &input); err != nil {
				t.Fatal(err)
			}
			input["rowCount"] = json.RawMessage(strconv.Itoa(rows))
			if rows == 10 {
				input["columnGap"] = json.RawMessage("2")
			}
			payload, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			job := exampleJob(t, payload)
			view, err := protocol.DecodeTreeResponse(job, runLayoutJSON(t, payload))
			if err != nil {
				t.Fatal(err)
			}
			checkTree(t, job.Input, view)
			if rows == 1 && view.Layout.Rows <= 1 {
				t.Fatal("missing height fallback")
			}
		})
	}
}

func TestLayoutRowPreference(t *testing.T) {
	const root = `{"layoutType":"tree","nodes":[{"id":"root"}],"edges":[],"rowPreference":`
	data := []byte(root + `{"min":8,"target":12,"max":16}}`)
	var result protocol.TreeResponse
	if err := json.Unmarshal(runLayoutJSON(t, data), &result); err != nil {
		t.Fatal(err)
	}
	if result.TargetRowCount != 12 || result.Layout.Rows != 12 {
		t.Fatalf("expected configured height 12, got target %d and height %d", result.TargetRowCount, result.Layout.Rows)
	}
}

func TestDAGDefaultHeightAndFallback(t *testing.T) {
	root := `{"layoutType":"dag","nodes":[{"id":"a"}],"edges":[]}`
	fixed := `{"layoutType":"dag","rowCount":1,"nodes":[{"id":"a"}],"edges":[],"fixedPositions":{"a":[2,200]}}`
	for _, test := range []struct {
		data         string
		target, rows int
	}{{root, 15, 15}, {fixed, 1, 201}} {
		var result protocol.GraphResponse[layout.GridView]
		if err := json.Unmarshal(runLayoutJSON(t, []byte(test.data)), &result); err != nil {
			t.Fatal(err)
		}
		if result.TargetRowCount != test.target || result.Layout.Rows != test.rows {
			t.Fatalf("expected target %d and %d rows, got %d, %d", test.target, test.rows, result.TargetRowCount, result.Layout.Rows)
		}
		if test.target != test.rows && (len(result.Warnings) != 1 || result.Warnings[0].Code != "row_count_fallback") {
			t.Fatalf("missing height fallback warning: %+v", result.Warnings)
		}
	}
}
