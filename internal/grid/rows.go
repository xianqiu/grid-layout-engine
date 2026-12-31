package grid

import (
	"errors"
	"fmt"
	"math"
)

// RowPreference sets the preferred height when choosing a layout.
type RowPreference struct {
	Min    int `json:"min"`
	Target int `json:"target"`
	Max    int `json:"max"`
}

func DefaultRowPreference() RowPreference {
	return RowPreference{Min: 10, Target: 15, Max: 20}
}

func IsRowSearchFailure(err error) bool {
	return errors.Is(err, ErrNoLayoutFound) || errors.Is(err, ErrResourceLimit)
}

func ValidateRowPreference(preference RowPreference) error {
	if preference.Min < 1 || preference.Target < preference.Min || preference.Max < preference.Target {
		return fmt.Errorf("%w: rowPreference requires 1 <= min <= target <= max", ErrInvalidInput)
	}
	return nil
}

// RowSearch supplies layout-specific operations to the shared height search.
type RowSearch[T any] struct {
	// Probe searches within a canvas of the given height.
	Probe func(rows int) (T, error)
	// Baseline searches for a feasible starting point after the preferred probes fail.
	Baseline func() (T, error)
	// RequiredRows is a feasible height for this candidate, used to bound
	// fallback probes. It may be the full canvas or the occupied extent,
	// depending on whether the solver can trim unused rows. Zero means no candidate.
	RequiredRows func(T) int
	// AcceptFallback may reject a fallback probe based on the original baseline.
	AcceptFallback func(rows int, candidate, baseline T) bool
}

func SolvePreferredRows[T any](requested int, preference RowPreference, search RowSearch[T]) (T, int, error) {
	var empty T
	if err := ValidateRowPreference(preference); err != nil {
		return empty, 0, err
	}
	automatic := requested == 0
	target := requested
	if automatic {
		target = preference.Target
	}

	const maxAttempts = 7
	attempted := make(map[int]bool, maxAttempts)
	try := func(rows int) (T, error) {
		attempted[rows] = true
		return search.Probe(rows)
	}

	candidates := []int{target}
	if automatic && target < preference.Max {
		candidates = append(candidates, target+1, preference.Max)
	}
	if automatic && preference.Min < target {
		candidates = append(candidates, preference.Min)
	}
	var failures error
	for _, rows := range candidates {
		if attempted[rows] {
			continue
		}
		view, err := try(rows)
		if err == nil || !IsRowSearchFailure(err) {
			return view, target, err
		}
		failures = errors.Join(failures, err)
	}

	baseline, baselineErr := search.Baseline()
	best := baseline
	if baselineErr != nil {
		if !IsRowSearchFailure(baselineErr) {
			return empty, target, baselineErr
		}
		baseline, best = empty, empty
	}

	// A failed heuristic probe only rules out repeating that probe. Sample
	// unresolved intervals without assuming feasibility is monotonic.
	for len(attempted) < maxAttempts {
		upper := search.RequiredRows(best)
		rows := nextRowProbe(target, upper, attempted)
		if rows == 0 {
			break
		}
		view, err := try(rows)
		if err == nil {
			if search.AcceptFallback != nil && !search.AcceptFallback(rows, view, baseline) {
				continue
			}
			if upper == 0 || search.RequiredRows(view) < upper {
				best = view
			}
		} else if !IsRowSearchFailure(err) {
			return empty, target, err
		} else {
			failures = errors.Join(failures, err)
		}
	}
	if search.RequiredRows(best) > 0 {
		return best, target, nil
	}
	return empty, target, errors.Join(baselineErr, failures)
}

func nextRowProbe(target, upper int, attempted map[int]bool) int {
	if upper == 0 {
		// Without a feasible upper bound, expand the range exponentially.
		if target < 2 {
			target = 2
		}
		for attempted[target] {
			if target > math.MaxInt/2 {
				return 0
			}
			target *= 2
		}
		return target
	}
	if upper-1 <= target {
		return 0
	}

	// Try the neighbor below the best known height first. Then bisect the
	// largest untried interval, including those below failed probes.
	if !attempted[upper-1] {
		return upper - 1
	}
	best, span := 0, 0
	for left := range attempted {
		if left < target || left >= upper {
			continue
		}
		right := upper
		for tried := range attempted {
			if tried > left && tried < right {
				right = tried
			}
		}
		if gap := right - left; gap > 1 && (gap > span || gap == span && left < best) {
			best, span = left, gap
		}
	}
	if span == 0 {
		return 0
	}
	return best + span/2
}
