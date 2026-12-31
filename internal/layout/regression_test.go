package layout

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"grid-layout-engine/internal/grid"
)

func syntheticGraph(count int, links [][2]int) grid.Input {
	in := grid.Input{RowGap: 1, ColumnGap: 1}
	for i := range count {
		in.Nodes = append(in.Nodes, grid.Node{ID: strconv.Itoa(i), MinWidth: 2 + i%3})
	}
	for _, e := range links {
		in.Edges = append(in.Edges, grid.Edge{U: strconv.Itoa(e[0]), V: strconv.Itoa(e[1])})
	}
	return in
}

func checkRoutes(t *testing.T, view GridView, expected []grid.Edge) {
	t.Helper()
	missing := make(map[grid.Edge]bool, len(expected))
	for _, e := range expected {
		missing[e] = true
	}
	for _, wire := range view.Edges {
		e := grid.Edge{U: wire.SourceNodeID, V: wire.TargetNodeID}
		if !missing[e] || len(wire.GridEdges) == 0 {
			t.Fatalf("unexpected or empty route %v", e)
		}
		delete(missing, e)
	}
	if len(missing) > 0 {
		t.Fatalf("missing routes %v", missing)
	}
}

func TestDAGFixtures(t *testing.T) {
	chain := make([][2]int, 0, 95)
	for i := 1; i < 96; i++ {
		chain = append(chain, [2]int{i - 1, i})
	}
	for _, tc := range []struct {
		name  string
		count int
		links [][2]int
	}{
		{"components-and-isolate", 6, [][2]int{{0, 1}, {2, 3}, {3, 4}}},
		{"shortcut", 3, [][2]int{{0, 1}, {1, 2}, {0, 2}}},
		{"split-and-join", 6, [][2]int{{0, 1}, {0, 2}, {1, 3}, {2, 3}, {3, 4}, {3, 5}}},
		{"source-chain", 96, chain},
		{"fanout", 6, [][2]int{{0, 1}, {0, 2}, {0, 3}, {0, 4}, {0, 5}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := syntheticGraph(tc.count, tc.links)
			if tc.name == "fanout" {
				in.FixedPositions = map[string]grid.Point{"0": {X: 1, Y: 6}}
			}
			view, _, err := buildPreferredDAGView(t.Context(), in, grid.DefaultRowPreference())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ValidateDAGView(t.Context(), in, view); err != nil {
				t.Fatal(err)
			}
			expected := in.Edges
			if tc.name == "shortcut" {
				expected = expected[:2]
			}
			checkRoutes(t, view, expected)
			for id, p := range in.FixedPositions {
				if n := view.Nodes[id]; n.Column != p.X || n.Row != p.Y {
					t.Fatalf("fixed node moved: %+v", n)
				}
			}
		})
	}
}

func TestDirectedCycleFixtures(t *testing.T) {
	in := syntheticGraph(7, [][2]int{{0, 1}, {1, 0}, {1, 2}, {2, 0}, {2, 3}, {3, 4}, {4, 5}, {5, 3}, {4, 4}})
	view, _, err := buildPreferredDirectedCycleView(t.Context(), in, grid.DefaultRowPreference())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateDirectedCycleView(t.Context(), in, view); err != nil {
		t.Fatal(err)
	}
	checkRoutes(t, view.GridView, in.Edges)
	var groups []string
	for _, g := range view.CycleGroups {
		ids := slices.Clone(g.NodeIDs)
		slices.Sort(ids)
		groups = append(groups, strings.Join(ids, ","))
	}
	slices.Sort(groups)
	if !slices.Equal(groups, []string{"0,1,2", "3,4,5"}) {
		t.Fatalf("wrong cycle groups %v", groups)
	}
}

func TestUndirectedFixtures(t *testing.T) {
	for name, links := range map[string][][2]int{
		"disconnected": {{0, 1}, {1, 2}, {2, 0}, {3, 4}, {4, 5}},
		"bipartite":    {{0, 3}, {0, 4}, {0, 5}, {1, 3}, {1, 4}, {1, 5}, {2, 3}, {2, 4}, {2, 5}},
		"mesh":         {{0, 1}, {1, 2}, {3, 4}, {4, 5}, {0, 3}, {1, 4}, {2, 5}, {5, 6}},
	} {
		t.Run(name, func(t *testing.T) {
			in := syntheticGraph(7, links)
			view, _, err := buildPreferredUndirectedView(t.Context(), in, grid.DefaultRowPreference())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ValidateUndirectedView(t.Context(), in, view); err != nil {
				t.Fatal(err)
			}
			checkRoutes(t, view, in.Edges)
		})
	}
}

func TestSiblingOrderFollowsEdges(t *testing.T) {
	for _, order := range [][]string{{"2", "1"}, {"1", "2"}} {
		in := syntheticGraph(3, nil)
		for _, id := range order {
			in.Edges = append(in.Edges, grid.Edge{U: "0", V: id})
		}
		view, err := BuildTreeView(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(view.Tree["0"].ChildIDs, order) {
			t.Fatalf("expected child order %v", order)
		}
		if err := ValidateTreeView(view, in.RowGap, in.ColumnGap); err != nil {
			t.Fatal(err)
		}
	}
}

func branchingTree(size int) grid.Input {
	links := make([][2]int, 0, size-1)
	for i := 1; i < size; i++ {
		links = append(links, [2]int{(i - 1) / 4, i})
	}
	return syntheticGraph(size, links)
}

func TestBranchingTrees(t *testing.T) {
	for _, size := range []int{50, 1000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			in := branchingTree(size)
			if size == 50 {
				in.Rows = 14
			}
			view, _, err := buildPreferredTreeView(t.Context(), in, grid.DefaultRowPreference())
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateTreeView(view, in.RowGap, in.ColumnGap); err != nil {
				t.Fatal(err)
			}
			if len(view.Tree) != size {
				t.Fatalf("got %d nodes", len(view.Tree))
			}
			for i, n := range in.Nodes {
				var children []string
				for j := 4*i + 1; j <= 4*i+4 && j < size; j++ {
					children = append(children, strconv.Itoa(j))
				}
				if !slices.Equal(view.Tree[n.ID].ChildIDs, children) {
					t.Fatalf("wrong children at %s", n.ID)
				}
			}
		})
	}
}

func BenchmarkBranchingTree(b *testing.B) {
	in := branchingTree(1000)
	for b.Loop() {
		if _, _, err := buildPreferredTreeView(b.Context(), in, grid.DefaultRowPreference()); err != nil {
			b.Fatal(err)
		}
	}
}
