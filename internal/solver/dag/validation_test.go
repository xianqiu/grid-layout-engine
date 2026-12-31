package dag

import (
	"strings"
	"testing"
)

func TestDAGWireCrossingRules(t *testing.T) {
	input := Input{Rows: 5, Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}, Edges: []Edge{{U: "a", V: "b"}, {U: "c", V: "d"}}}
	plan, err := Prepare(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	route := func(points ...Point) Line {
		line := Line{A: points[0], B: points[len(points)-1]}
		remaining := 100
		for i := 1; i < len(points); i++ {
			if !appendDAGSegment(&line, points[i-1], points[i], &remaining) {
				t.Fatal("invalid test path")
			}
		}
		return line
	}
	result := Layout{
		Positions: map[string]Point{"a": {X: 0, Y: 2}, "b": {X: 6, Y: 0}, "c": {X: 0, Y: 4}, "d": {X: 6, Y: 2}},
		Widths:    plan.widths,
		Lines: []Line{
			route(Point{X: 1, Y: 2}, Point{X: 4, Y: 2}, Point{X: 4, Y: 0}, Point{X: 6, Y: 0}),
			route(Point{X: 1, Y: 4}, Point{X: 4, Y: 4}, Point{X: 4, Y: 2}, Point{X: 6, Y: 2}),
		},
	}
	if _, err := plan.validateCandidate(t.Context(), 5, result); err == nil || !strings.Contains(err.Error(), "touches another wire") {
		t.Fatalf("expected an ambiguous bend junction to be rejected, got %v", err)
	}
	result.Positions["b"] = Point{X: 6, Y: 2}
	result.Positions["d"] = Point{X: 6, Y: 0}
	result.Lines[0] = route(Point{X: 1, Y: 2}, Point{X: 6, Y: 2})
	result.Lines[1] = route(Point{X: 1, Y: 4}, Point{X: 4, Y: 4}, Point{X: 4, Y: 0}, Point{X: 6, Y: 0})
	if _, err := plan.validateCandidate(t.Context(), 5, result); err != nil {
		t.Fatalf("valid crossing rejected: %v", err)
	}
}

func TestDAGFallbackHonorsRequestedHeight(t *testing.T) {
	fits, exceeds := dagCandidate{canvas: 5}, dagCandidate{canvas: 6}
	if preferDAGFallback(exceeds, fits, 5) || !preferDAGFallback(fits, exceeds, 5) {
		t.Fatal("a feasible requested height should take priority")
	}
}

func TestDAGCorridorDistributesBranchedNodes(t *testing.T) {
	input := Input{Nodes: []Node{{ID: "root"}}, RowGap: 1, ColumnGap: 1}
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		input.Nodes = append(input.Nodes, Node{ID: id})
		input.Edges = append(input.Edges, Edge{U: "root", V: id})
	}
	plan, err := Prepare(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	order := make([]int, len(plan.ranks))
	for i := range order {
		order[i] = i
	}
	single, err := plan.makeCorridor(t.Context(), order, false)
	if err != nil {
		t.Fatal(err)
	}
	spread, err := plan.makeCorridor(t.Context(), order, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range []dagCandidate{single, spread} {
		if _, err := plan.Validate(t.Context(), candidate.canvas, candidate.layout); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDAGIntervalTracksReuseOnlyDisjointIntervals(t *testing.T) {
	sections := []dagSection{{low: 1, high: 3}, {low: 3, high: 4}, {low: 5, high: 6}}
	if tracks := assignDAGTracks(sections); tracks != 2 || sections[0].track == sections[1].track {
		t.Fatalf("expected two tracks for closed intervals, got %d (%v)", tracks, sections)
	}
}

func TestDAGSharedPrefix(t *testing.T) {
	input := Input{
		Rows:  5,
		Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}},
		Edges: []Edge{{U: "a", V: "b"}, {U: "a", V: "c"}},
	}
	plan, err := Prepare(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	route := func(points ...Point) Line {
		line := Line{A: points[0], B: points[len(points)-1]}
		work := 100
		for i := 1; i < len(points); i++ {
			if !appendDAGSegment(&line, points[i-1], points[i], &work) {
				t.Fatal("invalid test path")
			}
		}
		return line
	}
	placement := Layout{
		Positions: map[string]Point{"a": {X: 0, Y: 2}, "b": {X: 6, Y: 0}, "c": {X: 6, Y: 4}},
		Widths:    plan.widths,
		Lines: []Line{
			route(Point{X: 1, Y: 2}, Point{X: 4, Y: 2}, Point{X: 4, Y: 0}, Point{X: 6, Y: 0}),
			route(Point{X: 1, Y: 2}, Point{X: 4, Y: 2}, Point{X: 4, Y: 4}, Point{X: 6, Y: 4}),
		},
	}
	candidate, err := plan.validateCandidate(t.Context(), 5, placement)
	if err != nil || candidate.score.GridEdges != 11 {
		t.Fatalf("expected one shared prefix counted once, got %+v, %v", candidate.score, err)
	}
	intact := placement.Lines[0].S
	placement.Lines[0].S = intact[1:]
	if _, err := plan.validateCandidate(t.Context(), 5, placement); err == nil || !strings.Contains(err.Error(), "one nonempty path") {
		t.Fatalf("expected missing source segment to be rejected even when another path owns it, got %v", err)
	}
	placement.Lines = []Line{
		route(Point{X: 1, Y: 2}, Point{X: 2, Y: 2}, Point{X: 2, Y: 1}, Point{X: 4, Y: 1}, Point{X: 4, Y: 2}, Point{X: 5, Y: 2}, Point{X: 5, Y: 0}, Point{X: 6, Y: 0}),
		route(Point{X: 1, Y: 2}, Point{X: 2, Y: 2}, Point{X: 2, Y: 3}, Point{X: 4, Y: 3}, Point{X: 4, Y: 2}, Point{X: 5, Y: 2}, Point{X: 5, Y: 4}, Point{X: 6, Y: 4}),
	}
	if _, err := plan.validateCandidate(t.Context(), 5, placement); err == nil || !strings.Contains(err.Error(), "rejoin") {
		t.Fatalf("expected split and rejoin to be rejected, got %v", err)
	}
}
