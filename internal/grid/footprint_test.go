package grid

import "testing"

func BenchmarkRowEnvelope(b *testing.B) {
	const height = 128
	positions := map[string]Point{"root": {}}
	widths := map[string]int{"root": 2}
	lines := make([]GridEdge, height)
	for i := range lines {
		lines[i] = GridEdge{{X: 2, Y: i}, {X: 2, Y: i + 1}}
	}
	for b.Loop() {
		rows := RowEnvelope(positions, widths, []string{"root"}, []int{0}, true, 0, 0, height, func(int) []GridEdge { return lines })
		if len(rows[height]) != 1 || rows[height][0].Left != 2 {
			b.Fatal("missing last row")
		}
	}
}
