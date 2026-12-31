package grid

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
)

func ValidPosition(p Point, width, rows int) bool {
	return p.X >= 0 && p.X <= math.MaxInt-width && p.Y >= 0 && p.Y < rows
}

func abs(n int) int { return max(n, -n) }

// A simple path can have at most two neighbors per vertex. Count extra
// contacts so validation still rejects branches and repeated segments.
type pathNeighbors[P GridPoint] struct {
	points [2]P
	degree int
}

func recordPathNeighbor[P GridPoint](neighbors map[P]pathNeighbors[P], from, to P) {
	at := neighbors[from]
	if at.degree < len(at.points) {
		at.points[at.degree] = to
	}
	at.degree++
	neighbors[from] = at
}

// simplePath checks that every edge belongs to one path from start to end.
func simplePath[P GridPoint](start, end P, neighbors map[P]pathNeighbors[P]) bool {
	if start == end || neighbors[start].degree != 1 || neighbors[end].degree != 1 {
		return false
	}
	previous, current := start, neighbors[start].points[0]
	for count := 2; count <= len(neighbors); count++ {
		if current == end {
			return count == len(neighbors)
		}
		next := neighbors[current]
		if next.degree != 2 {
			return false
		}
		if next.points[0] == previous {
			previous, current = current, next.points[1]
		} else {
			previous, current = current, next.points[0]
		}
	}
	return false
}

func ValidateGeometry(ctx context.Context, input Input, result Layout, widths map[string]int, shareSource bool) error {
	if len(result.Positions) != len(input.Nodes) || len(result.Widths) != len(input.Nodes) || len(result.Lines) != len(input.Edges) {
		return errors.New("layout must contain every node and edge")
	}
	rectangles := make(map[string]Rectangle, len(widths))
	rows := make(map[int][]Rectangle)
	for _, node := range input.Nodes {
		width := result.Widths[node.ID]
		if width < widths[node.ID] || node.Width > 0 && width != node.Width {
			return fmt.Errorf("node %q does not satisfy its width requirement", node.ID)
		}
		p, ok := result.Positions[node.ID]
		if !ok || !ValidPosition(p, width, input.Rows) {
			return fmt.Errorf("node %q is outside the canvas or missing", node.ID)
		}
		if fixed, ok := input.FixedPositions[node.ID]; ok && fixed != p {
			return fmt.Errorf("node %q is not at its fixed position", node.ID)
		}
		r := Rectangle{node.ID, p, width}
		rectangles[node.ID] = r
		rows[p.Y] = append(rows[p.Y], r)
	}
	if err := ValidateGaps(ctx, input.RowGap, input.ColumnGap, rows); err != nil {
		return err
	}

	used := make(map[GridEdge]int)
	neighbors := make(map[Point]pathNeighbors[Point])
	for i, line := range result.Lines {
		edge := input.Edges[i]
		if !rectangles[edge.U].contains(line.A) || !rectangles[edge.V].contains(line.B) {
			return fmt.Errorf("line %d has an invalid port", i)
		}
		clear(neighbors)
		for j, segment := range line.S {
			if j%256 == 0 && ctx != nil && ctx.Err() != nil {
				return ctx.Err()
			}
			p, q := segment[0], segment[1]
			validPoint := func(p Point) bool { return p.X >= 0 && p.Y >= 0 && p.Y <= input.Rows }
			horizontal := p.Y == q.Y && abs(p.X-q.X) == 1
			vertical := p.X == q.X && abs(p.Y-q.Y) == 1
			if !validPoint(p) || !validPoint(q) || !horizontal && !vertical {
				return fmt.Errorf("line %d has a segment that is not a canvas grid edge", i)
			}
			if err := validateSegmentContact(rows, i, edge, line.A, line.B, p, q); err != nil {
				return err
			}
			key := OrderedSegment[Point, GridEdge](segment[0], segment[1])
			if prior, exists := used[key]; exists && (!shareSource || input.Edges[prior].U != edge.U) {
				return fmt.Errorf("line %d repeats an occupied grid edge", i)
			}
			used[key] = i
			recordPathNeighbor(neighbors, segment[0], segment[1])
			recordPathNeighbor(neighbors, segment[1], segment[0])
		}
		if !simplePath(line.A, line.B, neighbors) {
			return fmt.Errorf("line %d must contain one nonempty path between its ports", i)
		}
	}
	return nil
}

type Rectangle struct {
	ID string
	Point
	Width int
}

func (r Rectangle) right() int { return r.X + r.Width }

func (r Rectangle) contains(p Point) bool {
	return p.X >= r.X && p.X <= r.right() && p.Y >= r.Y && p.Y <= r.Y+1
}

func ValidateGaps(ctx context.Context, rowGap, columnGap int, rows map[int][]Rectangle) error {
	if rowGap < 0 || columnGap < 0 {
		return errors.New("gaps must be nonnegative")
	}
	rowNumbers := make([]int, 0, len(rows))
	for y, row := range rows {
		rowNumbers = append(rowNumbers, y)
		sort.Slice(row, func(i, j int) bool { return row[i].X < row[j].X })
		for i := 1; i < len(row); i++ {
			if row[i].X-row[i-1].right() < columnGap {
				return rectangleGapError(row[i-1], row[i])
			}
		}
	}
	sort.Ints(rowNumbers)
	for i, y := range rowNumbers {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		for j := i + 1; j < len(rowNumbers) && rowNumbers[j]-y <= rowGap; j++ {
			left, right := rows[y], rows[rowNumbers[j]]
			for a, b := 0, 0; a < len(left) && b < len(right); {
				u, v := left[a], right[b]
				if v.X-u.right() < columnGap && u.X-v.right() < columnGap {
					return rectangleGapError(u, v)
				}
				if u.right() <= v.right() {
					a++
				} else {
					b++
				}
			}
		}
	}
	return nil
}

func rectangleGapError(a, b Rectangle) error {
	return fmt.Errorf("nodes %q and %q overlap or violate the minimum gap", a.ID, b.ID)
}

func validateSegmentContact(rows map[int][]Rectangle, lineIndex int, edge Edge, source, target, p, q Point) error {
	for _, point := range [2]Point{p, q} {
		for _, y := range [2]int{point.Y - 1, point.Y} {
			row := rows[y]
			// Gap validation makes right endpoints monotonic within a row.
			start := sort.Search(len(row), func(i int) bool { return row[i].right() >= point.X })
			for i := start; i < len(row) && row[i].X <= point.X; i++ {
				r := row[i]
				if r.contains(p) && r.contains(q) {
					return fmt.Errorf("line %d uses a grid edge of node %q", lineIndex, r.ID)
				}
				sourcePort := r.ID == edge.U && point == source
				targetPort := r.ID == edge.V && point == target
				if !sourcePort && !targetPort {
					return fmt.Errorf("line %d touches node %q outside its selected port", lineIndex, r.ID)
				}
			}
		}
	}
	return nil
}

// ValidateNodes checks geometry constraints independently of edge direction.
// Directed graph solvers validate endpoints and duplicates during graph traversal.
func ValidateNodes(input Input) (map[string]int, error) {
	if input.Rows < 1 || input.RowGap < 0 || input.ColumnGap < 0 {
		return nil, errors.New("rows must be positive and gaps must be nonnegative")
	}
	widths := make(map[string]int, len(input.Nodes))
	for _, node := range input.Nodes {
		if node.ID == "" || widths[node.ID] != 0 {
			return nil, fmt.Errorf("invalid or repeated node %q", node.ID)
		}
		if node.Width < 0 || node.MinWidth < 0 || node.Width > 0 && node.MinWidth > 0 {
			return nil, fmt.Errorf("node %q must have a fixed width or a minimum width", node.ID)
		}
		widths[node.ID] = max(1, node.Width, node.MinWidth)
	}
	for id, p := range input.FixedPositions {
		width, exists := widths[id]
		if !exists || !ValidPosition(p, width, input.Rows) {
			return nil, fmt.Errorf("invalid fixed position for node %q", id)
		}
	}
	return widths, nil
}

// ValidateInput also checks the edge set of a simple undirected graph.
func ValidateInput(input Input) (map[string]int, error) {
	widths, err := ValidateNodes(input)
	if err != nil {
		return nil, err
	}
	seen := make(map[Edge]bool, len(input.Edges))
	for _, edge := range input.Edges {
		if edge.U == edge.V {
			return nil, fmt.Errorf("self-loop at node %q", edge.U)
		}
		if widths[edge.U] == 0 || widths[edge.V] == 0 {
			return nil, fmt.Errorf("unknown node in edge %q — %q", edge.U, edge.V)
		}
		key := edge
		if key.U > key.V {
			key.U, key.V = key.V, key.U
		}
		if seen[key] {
			return nil, fmt.Errorf("repeated edge %q — %q", edge.U, edge.V)
		}
		seen[key] = true
	}
	return widths, nil
}
