package gridroute

import (
	"slices"
	"testing"
)

func TestSearchRespectsStepPolicyAndReusesWorkspace(t *testing.T) {
	workspace := &Workspace[coordinate]{}
	starts := []coordinate{{0, 0}}
	ends := []coordinate{{2, 0}}
	options := Options[coordinate]{
		StateLimit: 100,
		AllowStep: func(_, to coordinate, _, _ int, _ bool) bool {
			return to.X >= 0 && to.X <= 2 && to.Y >= 0 && to.Y <= 1 && to != (coordinate{1, 0})
		},
	}
	first := Search[coordinate, [2]coordinate](workspace, starts, ends, options)
	if first.Status != Found || first.Start != starts[0] || first.End != ends[0] || len(first.Segments) != 4 {
		t.Fatalf("unexpected detour: %+v", first)
	}
	saved := slices.Clone(first.Segments)
	options.StateLimit = 1
	second := Search[coordinate, [2]coordinate](workspace, starts, ends, options)
	if second.Status != StateLimit || second.Visited != 1 {
		t.Fatalf("unexpected limited search: %+v", second)
	}
	options.StateLimit = 100
	third := Search[coordinate, [2]coordinate](workspace, starts, []coordinate{{0, 1}}, options)
	if third.Status != Found || len(third.Segments) != 1 {
		t.Fatalf("unexpected route after limited search: %+v", third)
	}
	if !slices.Equal(first.Segments, saved) {
		t.Fatalf("reused workspace changed the previous route: %v", first.Segments)
	}
}

func BenchmarkSearchAcrossBlockedGrid(b *testing.B) {
	workspace := &Workspace[coordinate]{}
	starts, ends := []coordinate{{0, 7}}, []coordinate{{180, 7}}
	options := Options[coordinate]{
		StateLimit: 300_000,
		AllowStep: func(_, to coordinate, _, _ int, _ bool) bool {
			return to.X >= 0 && to.X <= 180 && to.Y >= 0 && to.Y < 15 &&
				(to.X != 60 || to.Y == 1) && (to.X != 120 || to.Y == 13)
		},
	}
	for b.Loop() {
		if result := Search[coordinate, [2]coordinate](workspace, starts, ends, options); result.Status != Found {
			b.Fatalf("route search failed: %v", result.Status)
		}
	}
}

func TestRouteQueueKeepsPriorityAndTieOrder(t *testing.T) {
	var queue routeQueue[coordinate]
	for _, step := range []routeStep[coordinate]{
		{order: 4, estimatedLength: 9},
		{order: 3, estimatedLength: 8, cost: routeCost{length: 3, bends: 1}},
		{order: 2, estimatedLength: 8, cost: routeCost{length: 3}},
		{order: 1, estimatedLength: 8, cost: routeCost{length: 3}},
		{order: 0, estimatedLength: 8, cost: routeCost{length: 2}},
	} {
		queue.push(step)
	}
	for _, want := range []int{1, 2, 3, 0, 4} {
		if got := queue.pop().order; got != want {
			t.Fatalf("popped step %d, want %d", got, want)
		}
	}
}
