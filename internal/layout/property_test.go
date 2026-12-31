package layout

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"grid-layout-engine/internal/grid"
)

func generatedJob(kind string, seed uint64) Job {
	rng := rand.New(rand.NewPCG(seed, 42))
	// A rooted tree is already transitively reduced. Add a back edge for a
	// single known cycle, or close a triangle for the undirected solver.
	links := [][2]int{{0, 1}, {1, 2}}
	n := 6 + rng.IntN(4)
	for i := 3; i < n; i++ {
		links = append(links, [2]int{rng.IntN(i), i})
	}

	if kind == "directed-cycle" || kind == "undirected" {
		links = append(links, [2]int{2, 0})
	}
	in := syntheticGraph(n, links)
	in.Nodes[0] = grid.Node{ID: "0", Width: 5}
	if kind == "dag" && seed%2 == 0 {
		in.FixedPositions = map[string]grid.Point{"0": {X: 1, Y: 4}}
	}
	return Job{Kind: kind, Input: in, Preference: grid.DefaultRowPreference()}
}

func TestGeneratedLayouts(t *testing.T) {
	for _, kind := range []string{"tree", "dag", "directed-cycle", "undirected"} {
		for seed := uint64(1); seed <= 6; seed++ {
			t.Run(fmt.Sprintf("%s/seed-%d", kind, seed), func(t *testing.T) {
				job := generatedJob(kind, seed)
				got, err := Solve(t.Context(), job)
				if err != nil {
					t.Fatal(err)
				}
				again, err := Solve(t.Context(), generatedJob(kind, seed))
				if err != nil || !reflect.DeepEqual(got, again) {
					t.Fatalf("unstable result: %v", err)
				}
				in := generatedJob(kind, seed).Input
				var graph GridView
				switch v := got.View.(type) {
				case TreeView:
					checkNodes(t, in, v.Layout.Nodes, v.Layout.Rows, v.Layout.Columns)
					if err := ValidateTreeView(v, in.RowGap, in.ColumnGap); err != nil {
						t.Fatal(err)
					}
					for _, node := range in.Nodes {
						var ids []string
						for _, e := range in.Edges {
							if e.U == node.ID {
								ids = append(ids, e.V)
							}
						}
						if !slices.Equal(ids, v.Tree[node.ID].ChildIDs) {
							t.Fatalf("wrong children of %s", node.ID)
						}
					}
					return
				case DirectedCycleView:
					if len(v.CycleGroups) != 1 {
						t.Fatal("expected one cycle")
					}
					ids := slices.Clone(v.CycleGroups[0].NodeIDs)
					slices.Sort(ids)
					if !slices.Equal(ids, []string{"0", "1", "2"}) {
						t.Fatalf("cycle members: %v", ids)
					}
					graph = v.GridView
				case GridView:
					graph = v
				default:
					t.Fatalf("unexpected view %T", v)
				}
				checkNodes(t, in, graph.Nodes, graph.Rows, graph.Columns)
				checkRoutes(t, graph, in.Edges)
				for _, wire := range graph.Edges {
					checkPath(t, graph, wire)
				}
			})
		}
	}
}

func checkNodes(t *testing.T, in grid.Input, nodes map[string]grid.GridRect, rows, columns int) {
	t.Helper()
	if len(nodes) != len(in.Nodes) {
		t.Fatalf("got %d nodes, want %d", len(nodes), len(in.Nodes))
	}
	for i, n := range in.Nodes {
		a, ok := nodes[n.ID]
		if !ok || a.Column < 0 || a.Row < 0 || a.Row >= rows || a.Column+a.Width > columns || a.Width < max(1, n.MinWidth) || n.Width > 0 && a.Width != n.Width {
			t.Fatalf("bad geometry for %s: %+v", n.ID, a)
		}
		if p, fixed := in.FixedPositions[n.ID]; fixed && (p.X != a.Column || p.Y != a.Row) {
			t.Fatalf("moved fixed node %s", n.ID)
		}
		for _, m := range in.Nodes[:i] {
			b := nodes[m.ID]
			if a.Row+in.RowGap >= b.Row && b.Row+in.RowGap >= a.Row && a.Column+a.Width+in.ColumnGap > b.Column && b.Column+b.Width+in.ColumnGap > a.Column {
				t.Fatalf("spacing conflict %s and %s", n.ID, m.ID)
			}
		}
	}
}

// Traverse unordered unit edges from the source. Every edge must belong to
// the same simple path, with no branch, cycle, or disconnected remainder.
func checkPath(t *testing.T, v GridView, w GridWire) {
	t.Helper()
	type point = [2]int
	onNode := func(id string, p point) bool {
		n := v.Nodes[id]
		return p[0] >= n.Column && p[0] <= n.Column+n.Width && (p[1] == n.Row || p[1] == n.Row+1)
	}
	if !onNode(w.SourceNodeID, w.SourcePort) || !onNode(w.TargetNodeID, w.TargetPort) {
		t.Fatalf("bad ports %+v", w)
	}
	neighbors := map[point][]point{}
	for _, e := range w.GridEdges {
		a, b := e[0], e[1]
		dx, dy := a[0]-b[0], a[1]-b[1]
		if dx*dx+dy*dy != 1 {
			t.Fatalf("non-unit edge %v", e)
		}
		for _, p := range e {
			if p[0] < 0 || p[0] > v.Columns || p[1] < 0 || p[1] > v.Rows {
				t.Fatalf("out of bounds %v", p)
			}
		}
		neighbors[a] = append(neighbors[a], b)
		neighbors[b] = append(neighbors[b], a)
	}
	seen := map[point]bool{}
	p := w.SourcePort
	for p != w.TargetPort {
		if seen[p] || len(neighbors[p]) != 1+min(len(seen), 1) {
			t.Fatalf("broken path at %v", p)
		}
		seen[p] = true
		next := neighbors[p][0]
		if seen[next] && len(neighbors[p]) == 2 {
			next = neighbors[p][1]
		}
		p = next
	}
	if len(neighbors[p]) != 1 || len(seen) != len(w.GridEdges) {
		t.Fatalf("incomplete path %+v", w)
	}
}

func BenchmarkSmallLayouts(b *testing.B) {
	for _, kind := range []string{"tree", "dag", "directed-cycle", "undirected"} {
		b.Run(kind, func(b *testing.B) {
			job := generatedJob(kind, 1)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Solve(b.Context(), job); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
