package directedcycle

import (
	"grid-layout-engine/internal/grid"
	"slices"
	"strings"
	"testing"
)

func TestSeparateCyclesAndSelfLoop(t *testing.T) {
	in := Input{Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "e"}, {ID: "f"}},
		Edges: []grid.Edge{{U: "a", V: "a"}, {U: "a", V: "b"}, {U: "b", V: "c"}, {U: "c", V: "b"}, {U: "d", V: "e"}, {U: "e", V: "d"}}}
	result, _, err := BuildPreferred(t.Context(), in, grid.DefaultRowPreference())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Validate(t.Context(), in, result); err != nil {
		t.Fatal(err)
	}
	var groups []string
	for _, g := range result.Groups {
		ids := slices.Clone(g.NodeIDs)
		slices.Sort(ids)
		groups = append(groups, strings.Join(ids, ","))
	}
	slices.Sort(groups)
	if !slices.Equal(groups, []string{"a", "b,c", "d,e"}) {
		t.Fatalf("groups %v", groups)
	}
	if len(result.Lines) != len(in.Edges) || result.Lines[0].A == result.Lines[0].B {
		t.Fatal("lost an edge or collapsed self-loop")
	}
	result.Groups = result.Groups[1:]
	if _, err := Validate(t.Context(), in, result); err == nil {
		t.Fatal("accepted missing cycle group")
	}
}
