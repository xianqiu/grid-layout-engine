package layout

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/limits"
)

func TestTreeLayoutAcceptsUnsortedNodes(t *testing.T) {
	input := grid.Input{
		Rows:      10,
		RowGap:    1,
		ColumnGap: 1,
		Nodes:     []grid.Node{{ID: "root"}, {ID: "left"}, {ID: "right"}},
		Edges:     []grid.Edge{{U: "root", V: "left"}, {U: "root", V: "right"}},
	}
	expected, err := BuildTreeView(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	input.Nodes = []grid.Node{{ID: "right"}, {ID: "left"}, {ID: "root"}}
	actual, err := BuildTreeView(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("node order changed the tree layout: %+v", actual)
	}
}

func TestTreeRejectsOversizedInputBeforeValidation(t *testing.T) {
	for _, input := range []grid.Input{
		{Nodes: make([]grid.Node, limits.Nodes+1)},
		{Edges: make([]grid.Edge, limits.LayoutEdges+1)},
	} {
		if _, err := BuildTreeView(t.Context(), input); !errors.Is(err, grid.ErrInputLimit) {
			t.Fatalf("expected input size error, got %v", err)
		}
	}
}

func TestTreeContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := BuildTreeView(ctx, grid.Input{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestTreeContextDeadline(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Time{})
	defer cancel()
	if _, err := BuildTreeView(ctx, grid.Input{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline error, got %v", err)
	}
}

func TestTreeViewGeometry(t *testing.T) {
	view := TreeView{
		RootID: "a",
		Tree:   map[string]grid.TreeItem{"a": {ChildIDs: []string{"b"}}, "b": {}},
		Layout: TreePlacement{
			Rows: 2, Columns: 5,
			Nodes: map[string]grid.GridRect{"a": {Width: 2, Row: 1}, "b": {Width: 2, Row: 1, Column: 3}},
			Branches: []grid.TreeBranch{{
				ParentID:  "a",
				Ports:     []grid.TreePort{{NodeID: "a", Port: [2]int{1, 1}}, {NodeID: "b", Port: [2]int{4, 1}}},
				GridEdges: [][2][2]int{{{1, 1}, {1, 0}}, {{1, 0}, {2, 0}}, {{2, 0}, {3, 0}}, {{3, 0}, {4, 0}}, {{4, 0}, {4, 1}}},
			}},
		},
	}
	if err := ValidateTreeView(view, 0, 1); err != nil {
		t.Fatalf("valid path between top-edge ports: %v", err)
	}
	if err := ValidateTreeView(view, -1, 1); err == nil {
		t.Fatal("accepted negative row gap")
	}
	branch := view.Layout.Branches[0]
	view.Layout.Branches[0].GridEdges = branch.GridEdges[1:]
	if err := ValidateTreeView(view, 0, 1); err == nil {
		t.Fatal("accepted disconnected port")
	}
	view.Layout.Branches[0] = branch
	view.Layout.Groups = map[string]grid.GridRect{"a": {Column: 3, Row: 1, Width: 2, Height: 2}}
	if err := ValidateTreeView(view, 0, 1); err == nil {
		t.Fatal("accepted group outside canvas")
	}
}

func TestDeepTreeWithWideLeaf(t *testing.T) {
	in := syntheticGraph(48, nil)
	in.Rows = 2
	for i, n := range in.Nodes[1:] {
		in.Edges = append(in.Edges, grid.Edge{U: in.Nodes[i].ID, V: n.ID})
	}
	in.Nodes[47] = grid.Node{ID: "47", Width: 128}
	result, err := Solve(t.Context(), Job{Kind: "tree", Input: in, Preference: grid.DefaultRowPreference()})
	if err != nil {
		t.Fatal(err)
	}
	v := result.View.(TreeView)
	checkNodes(t, in, v.Layout.Nodes, v.Layout.Rows, v.Layout.Columns)
	if err := ValidateTreeView(v, in.RowGap, in.ColumnGap); err != nil {
		t.Fatal(err)
	}
	if v.Layout.Rows > in.Rows && len(result.Warnings) == 0 {
		t.Fatal("silent height fallback")
	}
}
