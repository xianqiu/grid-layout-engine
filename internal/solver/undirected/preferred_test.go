package undirected

import (
	"grid-layout-engine/internal/grid"
	"testing"
)

func TestBridgeBetweenTrianglesAndIsolatedNode(t *testing.T) {
	in := grid.Input{Nodes: []grid.Node{{ID: "a", Width: 5}, {ID: "b"}, {ID: "c"}, {ID: "d", MinWidth: 4}, {ID: "e"}, {ID: "f"}, {ID: "g"}},
		Edges: []grid.Edge{{U: "a", V: "b"}, {U: "b", V: "c"}, {U: "c", V: "a"}, {U: "c", V: "d"}, {U: "d", V: "e"}, {U: "e", V: "f"}, {U: "f", V: "d"}}}
	result, _, err := BuildPreferred(t.Context(), in, grid.DefaultRowPreference())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Validate(t.Context(), in, result); err != nil {
		t.Fatal(err)
	}
	if _, ok := result.Positions["g"]; !ok || result.Widths["a"] != 5 || result.Widths["d"] < 4 {
		t.Fatal("lost isolated node or width constraint")
	}
	if len(result.Lines) != len(in.Edges) || len(result.Lines[3].S) == 0 {
		t.Fatal("missing bridge")
	}
	result.Lines[3].S = nil
	if _, err := Validate(t.Context(), in, result); err == nil {
		t.Fatal("accepted broken bridge")
	}
}
