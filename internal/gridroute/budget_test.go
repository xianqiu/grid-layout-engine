package gridroute

import (
	"testing"

	"grid-layout-engine/internal/limits"
)

func TestSearchBudgetLimitsOutput(t *testing.T) {
	budget := &Budget{Remaining: 100}
	if !budget.FitsOutput(limits.GridEdges-1, 1) || budget.FitsOutput(limits.GridEdges, 1) {
		t.Fatal("expected output to be accepted up to the limit")
	}
	if !budget.LimitReached || budget.Exhausted() {
		t.Fatal("exceeding the output limit should leave other candidates eligible")
	}
}
