package layout

import (
	"errors"
	"testing"

	"grid-layout-engine/internal/grid"
)

func TestValidateRejectsEmptyPortReuse(t *testing.T) {
	input := grid.Input{
		Rows:  4,
		Nodes: []grid.Node{{ID: "u", Width: 1}, {ID: "v", Width: 1}, {ID: "w", Width: 1}},
		Edges: []grid.Edge{{U: "u", V: "v"}, {U: "v", V: "w"}, {U: "u", V: "w"}},
	}
	result := grid.Layout{
		Widths:    map[string]int{"u": 1, "v": 1, "w": 1},
		Positions: map[string]grid.Point{"u": {X: 0, Y: 2}, "v": {X: 3, Y: 2}, "w": {X: 2, Y: 0}},
		Lines: []grid.Line{
			{A: grid.Point{X: 1, Y: 2}, B: grid.Point{X: 3, Y: 2}, S: []grid.GridEdge{{{X: 1, Y: 2}, {X: 2, Y: 2}}, {{X: 2, Y: 2}, {X: 3, Y: 2}}}},
			{A: grid.Point{X: 3, Y: 2}, B: grid.Point{X: 3, Y: 1}, S: []grid.GridEdge{{{X: 3, Y: 1}, {X: 3, Y: 2}}}},
			{A: grid.Point{X: 1, Y: 2}, B: grid.Point{X: 3, Y: 1}, S: nil},
		},
	}
	partial := input
	partial.Edges = input.Edges[:2]
	if err := Validate(partial, grid.Layout{Widths: result.Widths, Positions: result.Positions, Lines: result.Lines[:2]}); err != nil {
		t.Fatal(err)
	}
	if err := Validate(input, result); err == nil {
		t.Fatal("expected an error for a line with no grid edges of its own")
	}
}

func TestValidateIndependentCrossing(t *testing.T) {
	input := grid.Input{
		Rows:  5,
		Nodes: []grid.Node{{ID: "u", Width: 1}, {ID: "v", Width: 1}, {ID: "w", Width: 1}, {ID: "z", Width: 1}},
		Edges: []grid.Edge{{U: "u", V: "w"}, {U: "v", V: "z"}},
	}
	result := grid.Layout{
		Widths:    map[string]int{"u": 1, "v": 1, "w": 1, "z": 1},
		Positions: map[string]grid.Point{"u": {X: 0, Y: 2}, "v": {X: 3, Y: 0}, "w": {X: 5, Y: 2}, "z": {X: 3, Y: 4}},
		Lines: []grid.Line{
			{A: grid.Point{X: 1, Y: 2}, B: grid.Point{X: 5, Y: 2}},
			{A: grid.Point{X: 3, Y: 1}, B: grid.Point{X: 3, Y: 4}},
		},
	}
	for x := 1; x < 5; x++ {
		result.Lines[0].S = append(result.Lines[0].S, grid.GridEdge{{X: x, Y: 2}, {X: x + 1, Y: 2}})
	}
	for y := 1; y < 4; y++ {
		result.Lines[1].S = append(result.Lines[1].S, grid.GridEdge{{X: 3, Y: y}, {X: 3, Y: y + 1}})
	}
	if err := Validate(input, result); err != nil {
		t.Fatal(err)
	}
	input.Edges = append(input.Edges, grid.Edge{U: "u", V: "z"})
	result.Lines = append(result.Lines, grid.Line{A: result.Lines[0].A, B: result.Lines[1].B})
	if err := Validate(input, result); err == nil {
		t.Fatal("ordinary crossing improperly connects two independent lines")
	}
}

func TestValidateRejectsExtraGridEdges(t *testing.T) {
	input := grid.Input{
		Rows: 4, Nodes: []grid.Node{{ID: "u", Width: 1}, {ID: "v", Width: 1}}, Edges: []grid.Edge{{U: "u", V: "v"}},
	}
	result := grid.Layout{
		Widths:    map[string]int{"u": 1, "v": 1},
		Positions: map[string]grid.Point{"u": {X: 0, Y: 2}, "v": {X: 3, Y: 2}},
		Lines: []grid.Line{{
			A: grid.Point{X: 1, Y: 2}, B: grid.Point{X: 3, Y: 2},
			S: []grid.GridEdge{{{X: 1, Y: 2}, {X: 2, Y: 2}}, {{X: 2, Y: 2}, {X: 3, Y: 2}}, {{X: 2, Y: 0}, {X: 3, Y: 0}}},
		}},
	}
	if err := Validate(input, result); err == nil {
		t.Fatal("expected an error for an extra disconnected grid edge")
	}
	result.Lines[0].S[2] = grid.GridEdge{{X: 2, Y: 1}, {X: 2, Y: 2}}
	if err := Validate(input, result); err == nil {
		t.Fatal("expected an error for a branch off the path")
	}
}

func TestValidateIndexedBoundaryContact(t *testing.T) {
	input := grid.Input{
		Rows:  4,
		Nodes: []grid.Node{{ID: "a"}, {ID: "b"}, {ID: "obstacle"}},
		Edges: []grid.Edge{{U: "a", V: "b"}},
	}
	result := grid.Layout{
		Widths:    map[string]int{"a": 1, "b": 1, "obstacle": 1},
		Positions: map[string]grid.Point{"a": {X: 0, Y: 2}, "b": {X: 3, Y: 2}, "obstacle": {X: 1, Y: 1}},
		Lines:     []grid.Line{{A: grid.Point{X: 1, Y: 2}, B: grid.Point{X: 3, Y: 2}, S: []grid.GridEdge{{{X: 1, Y: 2}, {X: 2, Y: 2}}, {{X: 2, Y: 2}, {X: 3, Y: 2}}}}},
	}
	if err := Validate(input, result); err == nil {
		t.Fatal("expected an error for a line along a node boundary in the adjacent row")
	}
	result.Positions["obstacle"] = grid.Point{X: 0, Y: 1}
	if err := Validate(input, result); err == nil {
		t.Fatal("expected an error for a port shared with a different node")
	}
	result.Positions["obstacle"] = grid.Point{X: 0, Y: 0}
	if err := Validate(input, result); err != nil {
		t.Fatal(err)
	}
	input.RowGap = 2
	if err := Validate(input, result); err == nil {
		t.Fatal("expected an error for overlapping columns within the row gap")
	}
}

func TestValidateRejectsTouchingWireBends(t *testing.T) {
	input := grid.Input{
		Rows: 6, RowGap: 1, ColumnGap: 1,
		Nodes: []grid.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}},
		Edges: []grid.Edge{{U: "a", V: "b"}, {U: "c", V: "d"}},
	}
	result := grid.Layout{
		Widths: map[string]int{"a": 1, "b": 1, "c": 1, "d": 1},
		Positions: map[string]grid.Point{
			"a": {X: 0, Y: 2}, "b": {X: 4, Y: 5}, "c": {X: 4, Y: 0}, "d": {X: 7, Y: 2},
		},
		Lines: []grid.Line{
			{A: grid.Point{X: 1, Y: 2}, B: grid.Point{X: 4, Y: 5}, S: []grid.GridEdge{
				{{X: 1, Y: 2}, {X: 2, Y: 2}}, {{X: 2, Y: 2}, {X: 3, Y: 2}}, {{X: 3, Y: 2}, {X: 4, Y: 2}},
				{{X: 4, Y: 2}, {X: 4, Y: 3}}, {{X: 4, Y: 3}, {X: 4, Y: 4}}, {{X: 4, Y: 4}, {X: 4, Y: 5}},
			}},
			{A: grid.Point{X: 4, Y: 1}, B: grid.Point{X: 7, Y: 2}, S: []grid.GridEdge{
				{{X: 4, Y: 1}, {X: 4, Y: 2}}, {{X: 4, Y: 2}, {X: 5, Y: 2}}, {{X: 5, Y: 2}, {X: 6, Y: 2}}, {{X: 6, Y: 2}, {X: 7, Y: 2}},
			}},
		},
	}
	if err := Validate(input, result); err == nil {
		t.Fatal("accepted two independent wire bends at the same grid point")
	}
}

func TestValidateGridViewNodeHeight(t *testing.T) {
	input := grid.Input{Nodes: []grid.Node{{ID: "a"}}}
	view := GridView{Rows: 3, Columns: 1, Nodes: map[string]grid.GridRect{"a": {Width: 1, Height: 2}}}
	if _, err := ValidateDAGView(t.Context(), input, view); err == nil {
		t.Fatal("accepted a node spanning two rows")
	}
	view.Nodes["a"] = grid.GridRect{Width: 1, Height: 1}
	if _, err := ValidateDAGView(t.Context(), input, view); err != nil {
		t.Fatal(err)
	}
}

func TestDAGFixedNodesCanAbutHorizontallyOnDifferentRows(t *testing.T) {
	input := grid.Input{
		Rows: 3, RowGap: 1, ColumnGap: 1,
		Nodes:          []grid.Node{{ID: "a"}, {ID: "b"}},
		Edges:          []grid.Edge{{U: "a", V: "b"}},
		FixedPositions: map[string]grid.Point{"a": {X: 0, Y: 0}, "b": {X: 1, Y: 2}},
	}
	view, _, err := buildPreferredDAGView(t.Context(), input, grid.DefaultRowPreference())
	if err != nil || view.Rows != input.Rows {
		t.Fatalf("expected fixed layout in %d rows, got %d and %v", input.Rows, view.Rows, err)
	}
	if _, err := ValidateDAGView(t.Context(), input, view); err != nil {
		t.Fatal(err)
	}
}

func TestSolveRejectsInapplicableConstraints(t *testing.T) {
	input := grid.Input{Nodes: []grid.Node{{ID: "a"}}, FixedPositions: map[string]grid.Point{"a": {}}}
	for _, kind := range []string{"tree", "undirected", "directed-cycle"} {
		req := Job{Kind: kind, Input: input, Preference: grid.DefaultRowPreference()}
		if _, err := Solve(t.Context(), req); !errors.Is(err, grid.ErrInvalidInput) {
			t.Fatalf("%s with fixed positions: %v", kind, err)
		}
	}
}
