package treefold

import (
	"slices"
	"strconv"
	"testing"
)

func TestTreeFoldBalancePreservesGeometryAndOrder(t *testing.T) {
	input := Input{
		Rows: 7, RowGap: 1, ColumnGap: 1,
		Nodes: []Node{{ID: "root"}, {ID: "a"}, {ID: "b"}},
		Edges: []Edge{{U: "root", V: "a"}, {U: "root", V: "b"}},
	}
	view := TreeView{
		RootID: "root",
		Tree:   map[string]TreeItem{"root": {ChildIDs: []string{"a", "b"}}, "a": {}, "b": {}},
		Layout: TreePlacement{
			Rows: 7, Columns: 5,
			Nodes: map[string]TreeRect{
				"root": {Column: 0, Row: 0, Width: 1},
				"a":    {Column: 4, Row: 4, Width: 1},
				"b":    {Column: 4, Row: 6, Width: 1},
			},
			Groups: map[string]TreeRect{"root": {Column: 4, Row: 4, Width: 1, Height: 3}},
		},
	}
	ctx := t.Context()
	view.Layout.Branches = routeTreeViewKeepingBranches(ctx, input, view, nil, nil, newTreeRouteBudget(ctx))
	if err := ValidateTreeView(view, 1, 1); err != nil {
		t.Fatal(err)
	}
	balanced, err := balanceTreeFold(ctx, input, view, newTreeRouteBudget(ctx))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTreeView(balanced, 1, 1); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(balanced.Tree["root"].ChildIDs, []string{"a", "b"}) {
		t.Fatal("child order changed")
	}
}

func TestUnfoldedTreeWithOneColumnGap(t *testing.T) {
	input := Input{
		RowGap: 1, ColumnGap: 1,
		Nodes: []Node{{ID: "root", Width: 2}, {ID: "a"}, {ID: "b"}, {ID: "c"}},
		Edges: []Edge{{U: "root", V: "a"}, {U: "root", V: "b"}, {U: "root", V: "c"}},
	}
	view, err := BuildTreeView(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	root := view.Layout.Nodes["root"]
	if err := ValidateTreeView(view, input.RowGap, input.ColumnGap); err != nil {
		t.Fatal(err)
	}
	branch := view.Layout.Branches[0]
	right := root.Column + root.Width
	top, bottom := [2]int{right, root.Row}, [2]int{right, root.Row + 1}
	if slices.Contains(branch.GridEdges, [2][2]int{top, bottom}) {
		t.Fatal("trunk overlaps the node boundary between the ports")
	}
}

func TestTreeWithTracksRoutesMixedSubtreesWithinHeight(t *testing.T) {
	input := Input{
		Rows: 5, RowGap: 1, ColumnGap: 1,
		Nodes: []Node{{ID: "root", Width: 2}, {ID: "branch"}, {ID: "chain"}, {ID: "file"}},
		Edges: []Edge{{U: "root", V: "branch"}, {U: "root", V: "chain"}, {U: "root", V: "file"}},
	}
	for i := range 12 {
		id := strconv.Itoa(i)
		input.Nodes = append(input.Nodes, Node{ID: id, MinWidth: 1 + i%3})
		input.Edges = append(input.Edges, Edge{U: "branch", V: id})
	}
	input.Nodes = append(input.Nodes, Node{ID: "chain-end"})
	input.Edges = append(input.Edges, Edge{U: "chain", V: "chain-end"})
	view, err := buildTreeView(t.Context(), input, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTreeView(view, input.RowGap, input.ColumnGap); err != nil {
		t.Fatal(err)
	}
	if view.Layout.Rows > input.Rows {
		t.Fatal("tree exceeds requested height")
	}
}

func TestTreeTrackVariableWidths(t *testing.T) {
	for _, tc := range []struct {
		rows   int
		widths []int
	}{
		{4, []int{1, 10, 10, 1}},
		{6, []int{2, 2, 2, 2, 2, 2, 2}},
		{5, []int{10, 2, 4}},
	} {
		in := Input{Rows: tc.rows, RowGap: 1, ColumnGap: 2, Nodes: []Node{{ID: "root", Width: 2}}}
		for i, w := range tc.widths {
			id := strconv.Itoa(i)
			in.Nodes = append(in.Nodes, Node{ID: id, Width: w})
			in.Edges = append(in.Edges, Edge{U: "root", V: id})
		}
		view, err := buildTreeView(t.Context(), in, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateTreeView(view, in.RowGap, in.ColumnGap); err != nil {
			t.Fatal(err)
		}
		for _, n := range in.Nodes {
			if view.Layout.Nodes[n.ID].Width != n.Width {
				t.Fatalf("width changed for %s", n.ID)
			}
		}
	}
}

func TestTreeTrackBranchRouting(t *testing.T) {
	for _, rows := range []int{4, 9} {
		input := Input{
			Rows: rows, RowGap: 1, ColumnGap: 1,
			Nodes: []Node{{ID: "root", Width: 2}, {ID: "a"}, {ID: "b"}, {ID: "c"}},
			Edges: []Edge{{U: "root", V: "a"}, {U: "root", V: "b"}, {U: "root", V: "c"}},
		}
		view, err := buildTreeView(t.Context(), input, true)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateTreeView(view, input.RowGap, input.ColumnGap); err != nil {
			t.Fatalf("rows %d: %v", rows, err)
		}
	}
}

func TestTreeTrackShortChainGeometry(t *testing.T) {
	input := Input{
		Rows: 2, RowGap: 1, ColumnGap: 1,
		Nodes: []Node{{ID: "root"}, {ID: "a"}, {ID: "b"}, {ID: "file"}},
		Edges: []Edge{{U: "root", V: "a"}, {U: "root", V: "b"}, {U: "b", V: "file"}},
	}
	view, err := buildTreeView(t.Context(), input, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateTreeView(view, input.RowGap, input.ColumnGap); err != nil {
		t.Fatal(err)
	}
}

func TestTreeTrackCompactsTailUntilAdjacentNodeGap(t *testing.T) {
	input := Input{Rows: 2, RowGap: 1, ColumnGap: 1, Nodes: []Node{{ID: "root"}, {ID: "wide"}, {ID: "tail"}}}
	branch := TreeBranch{ParentID: "root", Ports: []TreePort{
		{NodeID: "root", Port: [2]int{2, 0}}, {NodeID: "wide", Port: [2]int{4, 1}}, {NodeID: "tail", Port: [2]int{72, 0}},
	}, GridEdges: [][2][2]int{{{3, 0}, {3, 1}}, {{3, 1}, {4, 1}}}}
	for x := 2; x < 72; x++ {
		branch.GridEdges = append(branch.GridEdges, [2][2]int{{x, 0}, {x + 1, 0}})
	}
	view := TreeView{
		RootID: "root",
		Tree:   map[string]TreeItem{"root": {ChildIDs: []string{"wide", "tail"}}},
		Layout: TreePlacement{
			Columns: 76,
			Nodes: map[string]TreeRect{
				"root": {Width: 2}, "wide": {Column: 4, Row: 1, Width: 5}, "tail": {Column: 72, Width: 4},
			},
			Groups:   map[string]TreeRect{"root": {Column: 4, Width: 72, Height: 2}},
			Branches: []TreeBranch{branch},
		},
	}
	if err := compactTreeTrackTails(t.Context(), input, &view); err != nil {
		t.Fatal(err)
	}
	tail, wide := view.Layout.Nodes["tail"], view.Layout.Nodes["wide"]
	if tail.Column < wide.Column+wide.Width+input.ColumnGap || tail.Column+tail.Width > view.Layout.Columns {
		t.Fatal("tail violates gap or bounds")
	}
	if view.Layout.Branches[0].Ports[2].Port != [2]int{tail.Column, tail.Row} || !validTreeViewWires(view) {
		t.Fatal("disconnected tail")
	}
}

func TestTreeTrackCompactsColumnsAgainstOccupiedRows(t *testing.T) {
	leaf := func(width int) *treeTrackBlock {
		return &treeTrackBlock{height: 1, width: width, contour: []treeTrackSpan{{right: width}, {right: width}}}
	}
	block := treeTrackBlock{
		width: 30, height: 5, nodeRow: 2,
		children: []treeTrackChild{
			{offset: Point{X: 4, Y: 1}, block: leaf(2)},
			{offset: Point{X: 4, Y: 4}, block: leaf(20)},
			{offset: Point{X: 26, Y: 1}, block: leaf(4)},
		},
	}
	compactTreeTrackColumns(&block, 2, 1, 1)
	first, last := block.children[0], block.children[2]
	if last.offset.X < first.offset.X+first.block.width+1 || last.offset.X+last.block.width > block.width {
		t.Fatal("column violates minimum gap or exceeds bounds")
	}
}

func TestTreeFoldKeepsUnrelatedGroupGapsDuringRepair(t *testing.T) {
	input := Input{Rows: 15, RowGap: 1, ColumnGap: 1}
	parents := []int{0, 0, 0, 0, 0, 4, 2, 5, 4, 1, 4, 4, 5, 2, 4, 0, 4, 3, 3, 5, 3, 5, 5}
	for i := range len(parents) + 1 {
		input.Nodes = append(input.Nodes, Node{ID: strconv.Itoa(i), MinWidth: 2 + i%3})
	}
	for i, parent := range parents {
		input.Edges = append(input.Edges, Edge{U: strconv.Itoa(parent), V: strconv.Itoa(i + 1)})
	}
	view, err := BuildTreeView(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	for id, group := range view.Layout.Groups {
		parent := view.Layout.Nodes[id]
		gap := group.Column - parent.Column - parent.Width
		if gap < input.ColumnGap {
			t.Errorf("group %q violates minimum column gap: %d", id, gap)
		}
	}
}

func TestTreeFoldMixedSiblingsPreserveOrder(t *testing.T) {
	input := Input{Rows: 32, RowGap: 1, ColumnGap: 2, Nodes: []Node{{ID: "root", MinWidth: 2}}}
	for i := range 8 {
		id := strconv.Itoa(i)
		input.Nodes = append(input.Nodes, Node{ID: id, MinWidth: 2})
		input.Edges = append(input.Edges, Edge{U: "root", V: id})
	}
	input.Nodes = append(input.Nodes, Node{ID: "nested", MinWidth: 2})
	input.Edges = append(input.Edges, Edge{U: "7", V: "nested"})

	view, err := BuildTreeView(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	siblings := view.Tree["root"].ChildIDs
	for i := 1; i < len(siblings); i++ {
		a, b := view.Layout.Nodes[siblings[i-1]], view.Layout.Nodes[siblings[i]]
		if !lessPoint(Point{X: a.Column, Y: a.Row}, Point{X: b.Column, Y: b.Row}) {
			t.Fatalf("sibling %q does not precede %q", siblings[i-1], siblings[i])
		}
	}
	if len(view.Layout.unrouted) != 0 {
		t.Fatalf("unexpected unrouted connections: %v", view.Layout.unrouted)
	}
}

func TestTreeFoldBranchesHaveNoCycles(t *testing.T) {
	input := Input{Rows: 16, RowGap: 1, ColumnGap: 2}
	parents := []int{0, 0, 0, 0, 0, 3, 3, 2, 0, 1, 1, 2, 1, 0, 0, 2, 2}
	widths := []int{5, 5, 3, 2, 2, 4, 5, 5, 4, 3, 5, 5, 3, 2, 4, 4, 4, 4}
	for i, width := range widths {
		id := strconv.Itoa(i)
		input.Nodes = append(input.Nodes, Node{ID: id, MinWidth: width})
	}
	for i, parent := range parents {
		input.Edges = append(input.Edges, Edge{U: strconv.Itoa(parent), V: strconv.Itoa(i + 1)})
	}

	view, err := BuildTreeView(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Layout.unrouted) != 0 {
		t.Fatalf("unexpected unrouted connections: %v", view.Layout.unrouted)
	}
	for _, branch := range view.Layout.Branches {
		components := make(map[[2]int][2]int)
		find := func(p [2]int) [2]int {
			for {
				next, ok := components[p]
				if !ok {
					return p
				}
				p = next
			}
		}
		for _, edge := range branch.GridEdges {
			a, b := find(edge[0]), find(edge[1])
			if a == b {
				t.Fatalf("edge %v forms a cycle in branch %q", edge, branch.ParentID)
			}
			components[a] = b
		}
	}
}

func TestTreeWireCrossings(t *testing.T) {
	branch := func(id string, paths ...[][2]int) TreeBranch {
		result := TreeBranch{ParentID: id, Ports: []TreePort{{NodeID: id, Port: paths[0][0]}}}
		for _, path := range paths {
			for i := 1; i < len(path); i++ {
				result.GridEdges = append(result.GridEdges, [2][2]int{path[i-1], path[i]})
			}
			if end := path[len(path)-1]; end != paths[0][0] {
				result.Ports = append(result.Ports, TreePort{NodeID: id + "-child", Port: end})
			}
		}
		return result
	}
	horizontal := branch("a", [][2]int{{0, 1}, {1, 1}, {2, 1}})
	vertical := branch("b", [][2]int{{1, 0}, {1, 1}, {1, 2}})
	leftDown := branch("a", [][2]int{{0, 1}, {1, 1}, {1, 2}})
	topRight := branch("b", [][2]int{{1, 0}, {1, 1}, {2, 1}})
	fork := branch("a", [][2]int{{0, 1}, {1, 1}, {2, 1}}, [][2]int{{1, 1}, {1, 2}})
	cycle := branch("a", [][2]int{{0, 1}, {1, 1}, {1, 2}, {0, 2}, {0, 1}})
	tests := []struct {
		name     string
		branches []TreeBranch
		want     bool
	}{
		{"straight crossing", []TreeBranch{horizontal, vertical}, true},
		{"two turns", []TreeBranch{leftDown, topRight}, false},
		{"independent T", []TreeBranch{horizontal, branch("b", [][2]int{{1, 0}, {1, 1}})}, false},
		{"same family fork", []TreeBranch{fork}, true},
		{"contact with fork", []TreeBranch{fork, vertical}, false},
		{"cycle", []TreeBranch{cycle}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view := TreeView{Layout: TreePlacement{Branches: test.branches}}
			if got := validTreeViewWires(view); got != test.want {
				t.Errorf("validTreeViewWires() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestTreeTrackCompactsLeafSuffixBelowWideSubtree(t *testing.T) {
	leaf := &treeTrackBlock{width: 2, height: 1, contour: []treeTrackSpan{{right: 2}, {right: 2}}}
	subtree := &treeTrackBlock{
		width: 12, height: 9, nodeRow: 2,
		children: []treeTrackChild{{offset: Point{X: 10}, block: leaf}},
		contour:  make([]treeTrackSpan, 10),
	}
	subtree.contour[2], subtree.contour[3] = treeTrackSpan{right: 2}, treeTrackSpan{right: 2}
	subtree.contour[8] = treeTrackSpan{left: 10, right: 12}
	makeBlock := func() *treeTrackBlock {
		return &treeTrackBlock{width: 16, height: 14, nodeRow: 7, children: []treeTrackChild{
			{offset: Point{X: 4, Y: 1}, block: subtree},
			{offset: Point{X: 4, Y: 11}, block: leaf},
			{offset: Point{X: 4, Y: 13}, block: leaf},
		}}
	}
	compact := compactTreeTrackShape(makeBlock(), 2, 1, 2)
	a, b := compact.children[1], compact.children[2]
	if b.offset.Y < a.offset.Y+a.block.height+1 || b.offset.Y+b.block.height > compact.height {
		t.Fatal("leaf suffix violates gap or bounds")
	}

	subtree.contour[9] = treeTrackSpan{left: 1, right: 12}
	blocked := compactTreeTrackShape(makeBlock(), 2, 1, 2)
	if blocked.children[1].offset.Y < blocked.children[0].offset.Y+subtree.height+1 {
		t.Fatalf("leaf moved into the subtree's contour: %+v", blocked.children)
	}
}

func TestTreeTrackHeaderStopsAboveObstruction(t *testing.T) {
	branch := TreeBranch{ParentID: "root", Ports: []TreePort{
		{NodeID: "root", Port: [2]int{1, 4}},
		{NodeID: "child", Port: [2]int{7, 4}},
	}}
	for x := 2; x < 6; x++ {
		branch.GridEdges = append(branch.GridEdges, [2][2]int{{x, 0}, {x + 1, 0}})
	}
	for _, x := range []int{2, 6} {
		for y := 0; y < 4; y++ {
			branch.GridEdges = append(branch.GridEdges, [2][2]int{{x, y}, {x, y + 1}})
		}
	}
	branch.GridEdges = append(branch.GridEdges, [2][2]int{{1, 4}, {2, 4}}, [2][2]int{{6, 4}, {7, 4}})
	view := TreeView{Layout: TreePlacement{
		Nodes: map[string]TreeRect{
			"root":  {Column: 0, Row: 4, Width: 1},
			"child": {Column: 7, Row: 4, Width: 1},
			"block": {Column: 4, Row: 3, Width: 1},
		},
		Branches: []TreeBranch{branch},
	}}
	input := Input{Nodes: []Node{{ID: "root"}, {ID: "child"}, {ID: "block"}}}
	headers := []treeTrackHeader{{left: 2, right: 6, row: 0, limit: 4, feeders: []int{2, 6}}}
	if err := compactTreeTrackHeaders(t.Context(), input, &view, headers); err != nil {
		t.Fatal(err)
	}
	got := view.Layout.Branches[0]
	if !slices.Equal(got.Ports, branch.Ports) || !validTreeViewWires(view) {
		t.Fatal("damaged branch")
	}
	for _, edge := range got.GridEdges {
		if edge[0][0] == 4 && edge[1][0] == 5 && edge[0][1] >= 3 {
			t.Fatal("header touches obstruction")
		}
	}
}

func TestSlidingTreeTrackPortRemovesUnusedFeeder(t *testing.T) {
	branch := TreeBranch{
		ParentID: "parent",
		Ports: []TreePort{
			{NodeID: "parent", Port: [2]int{0, 0}},
			{NodeID: "child", Port: [2]int{2, 3}},
		},
		GridEdges: [][2][2]int{
			{{0, 0}, {1, 0}},
			{{1, 0}, {1, 1}},
			{{1, 1}, {1, 2}},
			{{1, 2}, {1, 3}},
			{{1, 3}, {2, 3}},
		},
	}
	moved, ok := slideTreeTrackPort(branch, 1, 1, -1)
	if !ok || moved.Ports[1].Port != [2]int{2, 1} || len(moved.GridEdges) != 3 {
		t.Fatalf("expected the unused feeder tail to be removed, got %+v", moved)
	}
	view := TreeView{Layout: TreePlacement{Branches: []TreeBranch{moved}}}
	if !validTreeViewWires(view) {
		t.Fatal("the shortened branch must remain connected")
	}
	view.Layout.Branches[0].GridEdges = append(moved.GridEdges, [2][2]int{{1, 1}, {1, 2}})
	if validTreeViewWires(view) {
		t.Fatal("accepted a wire ending outside a port")
	}
}

func TestWireValidatorClearsStateAfterRejectedCandidate(t *testing.T) {
	branch := TreeBranch{
		ParentID: "parent",
		Ports: []TreePort{
			{NodeID: "parent", Port: [2]int{0, 0}},
			{NodeID: "child", Port: [2]int{1, 0}},
		},
		GridEdges: [][2][2]int{{{0, 0}, {1, 0}}},
	}
	valid := TreeView{Layout: TreePlacement{Branches: []TreeBranch{branch}}}
	invalid := TreeView{Layout: TreePlacement{Branches: []TreeBranch{branch, branch}}}
	validator := newTreeWireValidator()
	if validator.valid(invalid) {
		t.Fatal("accepted overlapping branches")
	}
	for range 2 {
		if validator.valid(valid) {
			continue
		}
		t.Fatal("validation retained occupancy from a previous candidate")
	}
}
