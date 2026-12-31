package gridroute

import (
	"context"

	"grid-layout-engine/internal/limits"
)

// Budget bounds work and emitted segments within a routing request.
type Budget struct {
	Context      context.Context
	Remaining    int
	LimitReached bool
}

func (b *Budget) canceled() bool {
	return b != nil && b.Context != nil && b.Context.Err() != nil
}

func (b *Budget) exhausted() bool {
	return b != nil && (b.Remaining == 0 || b.canceled())
}

func (b *Budget) fitsOutput(segments, additional int) bool {
	if additional <= limits.GridEdges-segments {
		return true
	}
	if b != nil {
		b.LimitReached = true
	}
	return false
}

func (b *Budget) spend(work int) bool {
	if b == nil {
		return true
	}
	if b.canceled() {
		return false
	}
	if work > b.Remaining {
		b.Remaining = 0
		return false
	}
	b.Remaining -= work
	return true
}

// Exhausted reports whether the request has no remaining search work.
func (b *Budget) Exhausted() bool { return b.exhausted() }

// Spend charges work incurred outside the route search.
func (b *Budget) Spend(work int) bool { return b.spend(work) }

func (b *Budget) Canceled() bool { return b.canceled() }

// FitsOutput checks that appending segments stays within the output cap.
func (b *Budget) FitsOutput(segments, additional int) bool { return b.fitsOutput(segments, additional) }
