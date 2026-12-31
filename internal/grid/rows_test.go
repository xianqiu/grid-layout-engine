package grid

import (
	"errors"
	"testing"
)

func TestHeightProbeKeepsLowerIntervalsAfterSearchFailure(t *testing.T) {
	var heights []int
	view, target, err := SolvePreferredRows(10, DefaultRowPreference(), RowSearch[int]{Probe: func(rows int) (int, error) {
		heights = append(heights, rows)
		if rows == 14 {
			return 12, nil
		}
		return 0, ErrResourceLimit
	}, Baseline: func() (int, error) { return 20, nil }, RequiredRows: func(rows int) int { return rows }})
	if err != nil || view != 12 || target != 10 {
		t.Fatalf("got height %d, target %d and error %v after %v", view, target, err, heights)
	}
}

func TestHeightFallbackDiscardsPartialBaseline(t *testing.T) {
	view, _, err := SolvePreferredRows(10, DefaultRowPreference(), RowSearch[int]{Probe: func(int) (int, error) {
		return 0, ErrNoLayoutFound
	}, Baseline: func() (int, error) { return 20, ErrResourceLimit }, RequiredRows: func(rows int) int { return rows }})
	if view != 0 || !errors.Is(err, ErrResourceLimit) {
		t.Fatalf("got view %d and error %v after every candidate failed", view, err)
	}
}
