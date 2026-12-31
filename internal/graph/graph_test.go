package graph

import (
	"errors"
	"reflect"
	"testing"
)

func TestTopologicalSortAndReduction(t *testing.T) {
	g := Graph{
		Nodes: []string{"w", "u", "v", "isolated"},
		Edges: []Edge{{"u", "w"}, {"u", "v"}, {"v", "w"}},
	}
	order, err := TopologicalSort(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := map[string]int{"u": 0, "v": 1, "w": 2, "isolated": 3}
	if !reflect.DeepEqual(order, wantOrder) {
		t.Fatalf("topological numbering = %v", order)
	}
	reduced, _, err := ReduceAcyclic(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reduced.Nodes, g.Nodes) || !reflect.DeepEqual(reduced.Edges, g.Edges[1:]) {
		t.Fatalf("unexpected reduction: %v", reduced)
	}
	g.Edges = append(g.Edges, Edge{"w", "u"})
	if _, err := TopologicalSort(t.Context(), g); !errors.Is(err, ErrCycle) {
		t.Fatalf("expected a cycle, got %v", err)
	}
}

func TestStrongComponentsKeepOneWayBridge(t *testing.T) {
	g := Graph{Nodes: []string{"d", "b", "a", "c", "alone"}, Edges: []Edge{{"a", "b"}, {"b", "a"}, {"b", "c"}, {"c", "d"}, {"d", "c"}, {"d", "d"}}}
	groups, err := StronglyConnectedComponents(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	// Members retain input order. Only the bridge constrains component order.
	indices := make(map[string]int)
	for i, group := range groups {
		for _, id := range group {
			indices[id] = i
		}
	}
	if len(groups) != 3 || len(indices) != 5 || !reflect.DeepEqual(groups[indices["a"]], []string{"b", "a"}) ||
		!reflect.DeepEqual(groups[indices["c"]], []string{"d", "c"}) || !reflect.DeepEqual(groups[indices["alone"]], []string{"alone"}) || indices["a"] >= indices["c"] {
		t.Fatalf("unexpected strong components %v", groups)
	}
}
