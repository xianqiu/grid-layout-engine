// Package partition solves ordered segmentation problems.
package partition

// Segment describes a contiguous half-open range and its chosen payload.
// Before is the cumulative cost of the partition preceding this segment.
type Segment[Cost, Value any] struct {
	Start, End int
	Before     Cost
	Value      Value
}

// Ordered finds the best partition of [0, size) into contiguous segments.
// candidates enumerates the possible last segments of each prefix. extend
// combines the prefix and segment costs. better must compare costs strictly,
// so ties keep the first candidate. Only the cheapest cost per prefix is
// retained, so extending a cheaper prefix must never make it more expensive
// than extending a costlier prefix by the same segment. Segments are returned
// last to first. A nil result means no partition was found.
func Ordered[Cost, Value any](
	size int,
	initial Cost,
	candidates func(end int, consider func(start int, value Value)),
	extend func(prior Cost, value Value) (Cost, bool),
	better func(a, b Cost) bool,
) []Segment[Cost, Value] {
	type prefix struct {
		cost  Cost
		value Value
		start int
		valid bool
	}
	best := make([]prefix, size+1)
	best[0] = prefix{cost: initial, valid: true}
	for end := 1; end <= size; end++ {
		candidates(end, func(start int, value Value) {
			prior := best[start]
			if !prior.valid {
				return
			}
			cost, ok := extend(prior.cost, value)
			if ok && (!best[end].valid || better(cost, best[end].cost)) {
				best[end] = prefix{cost: cost, value: value, start: start, valid: true}
			}
		})
	}
	if !best[size].valid {
		return nil
	}
	// Return the chain from the last segment to the first.
	segments := make([]Segment[Cost, Value], 0)
	for end := size; end > 0; {
		part := best[end]
		segments = append(segments, Segment[Cost, Value]{part.start, end, best[part.start].cost, part.value})
		end = part.start
	}
	return segments
}
