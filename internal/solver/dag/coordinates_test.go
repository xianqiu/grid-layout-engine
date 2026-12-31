package dag

import (
	"maps"
	"testing"
)

func TestDAGCoordinateConstraints(t *testing.T) {
	input := Input{
		Rows: 6, RowGap: 1, ColumnGap: 1,
		Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
		Edges: []Edge{{U: "a", V: "c"}, {U: "b", V: "d"}},
	}
	p, err := Prepare(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	original := map[string]Point{"a": {X: 2, Y: 0}, "b": {X: 2, Y: 4}, "c": {X: 8, Y: 2}, "d": {X: 10, Y: 0}}
	before := maps.Clone(original)
	best := dagCandidate{layout: Layout{Positions: original, Widths: p.widths}}
	got := p.compactDAGPlacement(best, []string{"a", "b", "c", "d"}, 8)
	if !maps.Equal(original, before) || len(got) != len(before) {
		t.Fatal("mutated source or lost nodes")
	}
	for id, pos := range before {
		if next, ok := got[id]; !ok || next.Y != pos.Y {
			t.Fatalf("missing node or changed row for %s", id)
		}
	}
	if got["a"] != before["a"] || got["b"] != before["b"] || got["c"].X <= got["a"].X || got["d"].X <= got["b"].X || got["d"].X < got["a"].X+1+input.ColumnGap {
		t.Fatalf("dependency or clearance violated: %v", got)
	}
}
