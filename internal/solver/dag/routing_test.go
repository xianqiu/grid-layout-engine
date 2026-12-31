package dag

import (
	"strconv"
	"testing"
)

func TestFanoutChainAndPortWidths(t *testing.T) {
	in := Input{Nodes: []Node{{ID: "root", MinWidth: 2}}, ColumnGap: 1, RowGap: 1}
	for i := range 10 {
		id := strconv.Itoa(i)
		in.Nodes = append(in.Nodes, Node{ID: id, Width: 3})
		in.Edges = append(in.Edges, Edge{U: "root", V: id})
	}
	p, err := Prepare(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	widths := p.compactPortWidths(0)
	if widths["root"] < 2 || widths["root"] > p.channelWidths()["root"] || widths["1"] != 3 {
		t.Fatalf("bad widths %v", widths)
	}
	candidate, err := p.makeFanoutChain(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Validate(t.Context(), candidate.canvas, candidate.layout); err != nil {
		t.Fatal(err)
	}
}

func TestRoutingRetryPreservesPlacement(t *testing.T) {
	in := Input{Nodes: []Node{{ID: "a"}, {ID: "b"}}, Edges: []Edge{{U: "a", V: "b"}}}
	p, err := Prepare(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	place := nodePlacement{positions: map[string]Point{"a": {X: 0, Y: 1}, "b": {X: 4, Y: 1}}, widths: p.widths, right: 5}
	budget := &searchBudget{Context: t.Context(), Remaining: 10000}
	result, ok := p.retryDAGRouting(t.Context(), 4, place, budget)
	if !ok {
		t.Fatal("failed to connect separated nodes")
	}
	if _, err := p.Validate(t.Context(), 4, result); err != nil {
		t.Fatal(err)
	}
	for id, pos := range place.positions {
		if result.Positions[id] != pos {
			t.Fatalf("moved %s", id)
		}
	}
}
