package treefold

func treeBranchDirections(branch TreeBranch) map[Point]wireDirections {
	points := make(map[Point]wireDirections, len(branch.GridEdges))
	addTreeBranchDirections(points, branch)
	return points
}

func addTreeBranchDirections(points map[Point]wireDirections, branch TreeBranch) {
	for _, edge := range branch.GridEdges {
		a, b := Point{X: edge[0][0], Y: edge[0][1]}, Point{X: edge[1][0], Y: edge[1][1]}
		points[a] |= wireDirection(a, b)
		points[b] |= wireDirection(b, a)
	}
}

type treeWireValidator struct {
	occupied, points   map[Point]wireDirections
	roots, ports, seen map[Point]bool
	queue              []Point
}

func newTreeWireValidator() treeWireValidator {
	return treeWireValidator{
		occupied: make(map[Point]wireDirections),
		points:   make(map[Point]wireDirections),
		roots:    make(map[Point]bool),
		ports:    make(map[Point]bool),
		seen:     make(map[Point]bool),
	}
}

func validTreeViewWires(view TreeView) bool {
	validator := newTreeWireValidator()
	return validator.valid(view)
}

func (validator *treeWireValidator) valid(view TreeView) bool {
	occupied, points := validator.occupied, validator.points
	roots, ports, seen := validator.roots, validator.ports, validator.seen
	clear(occupied)
	for _, branch := range view.Layout.Branches {
		clear(points)
		clear(roots)
		clear(ports)
		clear(seen)
		addTreeBranchDirections(points, branch)
		for point, mask := range points {
			prior := occupied[point]
			if prior != 0 && !independentCrossing(prior, mask) {
				return false
			}
			occupied[point] |= mask
		}
		for _, port := range branch.Ports {
			point := Point{X: port.Port[0], Y: port.Port[1]}
			if points[point] == 0 {
				return false
			}
			ports[point] = true
			if port.NodeID == branch.ParentID {
				roots[point] = true
			}
		}
		for point, mask := range points {
			if mask&(mask-1) == 0 && !ports[point] {
				return false
			}
		}
		// Each connected component must be a tree with exactly one source port.
		edgeCount := 0
		for start := range points {
			if seen[start] {
				continue
			}
			queue := append(validator.queue[:0], start)
			seen[start] = true
			edges, sources := 0, 0
			for i := 0; i < len(queue); i++ {
				point := queue[i]
				if roots[point] {
					sources++
				}
				for direction, offset := range directions {
					mask := wireDirectionMasks[direction]
					if points[point]&mask == 0 {
						continue
					}
					edges++
					next := Point{X: point.X + offset.X, Y: point.Y + offset.Y}
					if !seen[next] {
						seen[next] = true
						queue = append(queue, next)
					}
				}
			}
			validator.queue = queue
			edgeCount += edges / 2
			if sources != 1 || edges != 2*(len(queue)-1) {
				return false
			}
		}
		if edgeCount != len(branch.GridEdges) {
			return false
		}
	}
	return true
}
