package partition

import "testing"

func TestOrderedChoosesBestCombinationOfSegments(t *testing.T) {
	parts := Ordered(4, 2, func(end int, consider func(int, int)) {
		consider(end-1, 5)
		if end >= 2 {
			consider(end-2, 6)
		}
	}, func(prior, cost int) (int, bool) {
		return prior + cost, true
	}, func(a, b int) bool {
		return a < b
	})
	want := []Segment[int, int]{{Start: 2, End: 4, Before: 8, Value: 6}, {Start: 0, End: 2, Before: 2, Value: 6}}
	if len(parts) != len(want) || parts[0] != want[0] || parts[1] != want[1] {
		t.Fatalf("got %v, want %v", parts, want)
	}
}
