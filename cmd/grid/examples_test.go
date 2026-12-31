package main

import (
	"bytes"

	"os"
	"slices"
	"testing"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/layout"
	"grid-layout-engine/internal/protocol"
)

func TestExamples(t *testing.T) {
	for _, kind := range []string{"tree", "dag", "directed-cycle", "undirected"} {
		t.Run(kind, func(t *testing.T) {
			data, err := os.ReadFile("../../examples/" + kind + ".json")
			if err != nil {
				t.Fatal(err)
			}
			job := exampleJob(t, data)
			if job.Kind != kind {
				t.Fatalf("example has type %q", job.Kind)
			}
			result := runLayoutJSON(t, data)
			if kind == "tree" {
				view, err := protocol.DecodeTreeResponse(job, result)
				if err != nil {
					t.Fatal(err)
				}
				checkTree(t, job.Input, view)
				return
			}
			view, err := protocol.DecodeGraphResponse(job, result)
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "dag":
				_, err = layout.ValidateDAGView(t.Context(), job.Input, view.GridView)
			case "directed-cycle":
				_, err = layout.ValidateDirectedCycleView(t.Context(), job.Input, view)
			case "undirected":
				_, err = layout.ValidateUndirectedView(t.Context(), job.Input, view.GridView)
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func exampleJob(t *testing.T, data []byte) layout.Job {
	t.Helper()
	req, err := protocol.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	job, err := req.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	return job
}

func checkTree(t *testing.T, in grid.Input, view layout.TreeView) {
	t.Helper()
	if err := layout.ValidateTreeView(view, in.RowGap, in.ColumnGap); err != nil {
		t.Fatal(err)
	}
	children := map[string][]string{}
	for _, e := range in.Edges {
		children[e.U] = append(children[e.U], e.V)
	}
	for _, n := range in.Nodes {
		r := view.Layout.Nodes[n.ID]
		if r.Width < max(1, n.MinWidth) || n.Width > 0 && r.Width != n.Width || !slices.Equal(view.Tree[n.ID].ChildIDs, children[n.ID]) {
			t.Fatalf("changed width constraints or child order at %s", n.ID)
		}
	}
}

func runLayoutJSON(t *testing.T, data []byte) []byte {
	t.Helper()
	var out, diag bytes.Buffer
	if code := run(t.Context(), []string{"layout"}, bytes.NewReader(data), &out, &diag); code != 0 || diag.Len() != 0 {
		t.Fatalf("exit %d: %s, stdout %s", code, &diag, &out)
	}
	return out.Bytes()
}
