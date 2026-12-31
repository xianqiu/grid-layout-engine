package grid

import "testing"

func TestSimplePathRejectsRepeatedAndDisconnectedSegments(t *testing.T) {
	start, middle, end := Point{X: 0}, Point{X: 1}, Point{X: 2}
	neighbors := make(map[Point]pathNeighbors[Point])
	add := func(a, b Point) {
		recordPathNeighbor(neighbors, a, b)
		recordPathNeighbor(neighbors, b, a)
	}
	add(middle, end)
	add(start, middle)
	if !simplePath(start, end, neighbors) {
		t.Fatal("rejected a path with unordered segments")
	}
	add(middle, end)
	if simplePath(start, end, neighbors) {
		t.Fatal("accepted a repeated segment")
	}

	clear(neighbors)
	add(start, middle)
	add(middle, end)
	add(Point{Y: 2}, Point{X: 1, Y: 2})
	if simplePath(start, end, neighbors) {
		t.Fatal("accepted a disconnected segment")
	}
}
