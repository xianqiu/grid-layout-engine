package graph

import (
	"strconv"
	"testing"
)

func BenchmarkReduceAcyclicShortcuts(b *testing.B) {
	g := Graph{Nodes: make([]string, 2000)}
	for i := range g.Nodes {
		g.Nodes[i] = strconv.Itoa(i)
	}
	for i, id := range g.Nodes {
		for j := i + 1; j < min(i+9, len(g.Nodes)); j++ {
			g.Edges = append(g.Edges, Edge{From: id, To: g.Nodes[j]})
		}
	}
	for b.Loop() {
		if result, _, err := ReduceAcyclic(b.Context(), g); err != nil || len(result.Edges) != len(g.Nodes)-1 {
			b.Fatalf("got %d edges, err %v", len(result.Edges), err)
		}
	}
}
