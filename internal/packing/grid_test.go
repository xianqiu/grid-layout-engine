package packing

import "testing"

func TestPackGridUsesGapsWithinShapeRows(t *testing.T) {
	occupied := [][]Span{{{4, 4}}}
	items := []Item{
		{Rows: [][]Span{{{0, 1}, {5, 6}}}, Width: 6},
		{Rows: [][]Span{{{0, 1}}}, Width: 1},
	}
	positions, status := PackGrid(t.Context(), 6, occupied, items, 0, 0, 100)
	if status != Placed || len(positions) != 2 || positions[0] != (Offset{}) || positions[1] != (Offset{X: 2}) {
		t.Fatalf("got offsets %v, status %v", positions, status)
	}
	if len(occupied[0]) != 1 || occupied[0][0] != (Span{4, 4}) {
		t.Fatalf("packing mutated fixed occupancy: %v", occupied)
	}
}

func TestPackGridDistinguishesBudgetFromPlacementFailure(t *testing.T) {
	occupied := [][]Span{{{0, 5}}}
	items := []Item{{Rows: [][]Span{{{0, 1}}}, Width: 1}}
	if _, status := PackGrid(t.Context(), 5, occupied, items, 0, 0, 0); status != BudgetExhausted {
		t.Fatalf("got %v, want budget exhaustion", status)
	}
	if _, status := PackGrid(t.Context(), 5, occupied, items, 0, 0, 100); status != NoPlacement {
		t.Fatalf("got %v, want no placement", status)
	}
}

func TestPackGridRetriesWithConstrainedItemFirst(t *testing.T) {
	shape := [][]Span{{{0, 1}}}
	items := []Item{
		{Rows: shape, Width: 1, Bottom: 2},
		{Rows: shape, Width: 1, Top: 1, Bottom: 1},
	}
	occupied := make([][]Span, 3)
	positions, status := PackGrid(t.Context(), 1, occupied, items, 0, 0, 100)
	if status != Placed || len(positions) != 2 || positions[0] != (Offset{}) || positions[1] != (Offset{Y: 1}) {
		t.Fatalf("got offsets %v, status %v", positions, status)
	}
	if _, status := PackGrid(t.Context(), 1, occupied, items, 0, 0, 6); status != BudgetExhausted {
		t.Fatalf("got %v, want shared budget exhaustion", status)
	}
}

func BenchmarkWideFootprints(b *testing.B) {
	items := make([]Item, 120)
	rows := make([][]Span, 7)
	for i := range rows {
		rows[i] = []Span{{0, 2}, {4, 5}, {7, 9}, {11, 12}, {14, 15}}
	}
	for i := range items {
		items[i] = Item{Rows: rows, Width: 15, Bottom: 14}
	}
	occupied := make([][]Span, 15)
	for b.Loop() {
		if _, status := PackGrid(b.Context(), 2400, occupied, items, 1, 1, 5_000_000); status != Placed {
			b.Fatal(status)
		}
	}
}

func TestFindOffsetChargesConflictBatchBeforeAllocation(t *testing.T) {
	occupied := [][]Span{{{0, 1}, {3, 4}, {6, 7}}}
	item := Item{Rows: [][]Span{{{0, 1}}}, Width: 1}
	budget := 2
	var scratch []Span
	if _, status := findOffset(t.Context(), occupied, 10, item, &budget, &scratch); status != BudgetExhausted {
		t.Fatalf("expected an exhausted budget, got %v", status)
	}
	if cap(scratch) != 0 {
		t.Fatalf("allocated %d conflict slots for an over-budget batch", cap(scratch))
	}
}
