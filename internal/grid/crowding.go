package grid

import "slices"

func RowCrowding[P GridPoint](positions map[string]P, height int) int {
	points := make([]P, 0, len(positions))
	for _, point := range positions {
		points = append(points, point)
	}
	return PointCrowding(points, height)
}

// Sample overlapping horizontal neighborhoods so a long outer run is
// visible even when the remainder of the component uses many rows.
func PointCrowding[P GridPoint](points []P, height int) int {
	const window = 12
	if len(points) < window || height < 5 {
		return 0
	}
	slices.SortFunc(points, func(left, right P) int {
		a, b := Point(left), Point(right)
		if a.X != b.X {
			if a.X < b.X {
				return -1
			}
			return 1
		}
		return a.Y - b.Y
	})
	crowding := 0
	for i := 0; i+window <= len(points); i += window / 2 {
		var rows [window]int
		for j, point := range points[i : i+window] {
			rows[j] = Point(point).Y
		}
		slices.Sort(rows[:])
		run := 0
		for j, row := range rows {
			if j == 0 || rows[j-1] != row {
				run = 0
			}
			run++
			if run >= 9 && min(row, height-1-row) < height/4 {
				crowding++
			}
		}
	}
	return crowding
}
