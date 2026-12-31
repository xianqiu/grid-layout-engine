package gridroute

import (
	"grid-layout-engine/internal/grid"
	"sort"
)

func ConflictingRoutes[P grid.GridPoint, E grid.Segment[P], L grid.LineShape[P, E]](lines []L, routed []int, contested map[E]bool) []int {
	type conflict struct{ edge, count int }
	var ranked []conflict
	if len(contested) == 0 {
		return nil
	}
	for _, edge := range routed {
		count := 0
		for _, segment := range grid.Path[P, E](lines[edge]).S {
			if contested[segment] {
				count++
			}
		}
		if count > 0 {
			ranked = append(ranked, conflict{edge, count})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].count > ranked[j].count })
	result := make([]int, len(ranked))
	for i, item := range ranked {
		result[i] = item.edge
	}
	return result
}
