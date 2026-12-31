// Package gridroute searches for individual orthogonal paths on a grid.
package gridroute

import "math"

type coordinate struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type point interface {
	~struct {
		X int `json:"x"`
		Y int `json:"y"`
	}
}

var directions = [...]coordinate{{1, 0}, {0, -1}, {0, 1}, {-1, 0}}

type Status uint8

const (
	Found Status = iota
	NoPath
	StateLimit
	OutputLimit
	Canceled
)

// Workspace retains search memory between paths in one routing round.
type Workspace[P point] struct {
	targets  map[P]bool
	best     map[routeState[P]]routeCost
	previous map[routeState[P]]routeState[P]
	queue    routeQueue[P]
}

type Options[P point] struct {
	StateLimit int
	// AllowStep receives the direction before and after the step. A previous
	// direction of -1 means the path is leaving one of its start points.
	AllowStep    func(from, to P, previous, next int, target bool) bool
	AcceptLength func(int) bool
	Canceled     func() bool
}

type Result[P point, E ~[2]P] struct {
	Start, End P
	Segments   []E
	Visited    int
	Status     Status
}

type routeState[P point] struct {
	point P
	dir   int
}

type routeCost struct {
	bends, length, firstBend int
}

func (a routeCost) less(b routeCost) bool {
	if a.length != b.length {
		return a.length < b.length
	}
	if a.bends != b.bends {
		return a.bends < b.bends
	}
	return a.firstBend < b.firstBend
}

type routeStep[P point] struct {
	state           routeState[P]
	cost            routeCost
	order           int
	estimatedLength int
}

type routeQueue[P point] struct {
	steps []routeStep[P]
}

func (q routeQueue[P]) less(i, j int) bool {
	a, b := q.steps[i], q.steps[j]
	if a.estimatedLength != b.estimatedLength {
		return a.estimatedLength < b.estimatedLength
	}
	if a.cost.length != b.cost.length {
		return a.cost.length > b.cost.length
	}
	if a.cost == b.cost {
		return a.order < b.order
	}
	return a.cost.less(b.cost)
}

// The typed heap keeps route steps in reusable storage.
func (q *routeQueue[P]) push(step routeStep[P]) {
	q.steps = append(q.steps, step)
	for child := len(q.steps) - 1; child > 0; {
		parent := (child - 1) / 2
		if !q.less(child, parent) {
			break
		}
		q.steps[parent], q.steps[child] = q.steps[child], q.steps[parent]
		child = parent
	}
}

func (q *routeQueue[P]) pop() routeStep[P] {
	step := q.steps[0]
	last := len(q.steps) - 1
	q.steps[0] = q.steps[last]
	q.steps = q.steps[:last]
	for parent := 0; parent < last/2; {
		child := 2*parent + 1
		if right := child + 1; right < last && q.less(right, child) {
			child = right
		}
		if !q.less(child, parent) {
			break
		}
		q.steps[parent], q.steps[child] = q.steps[child], q.steps[parent]
		parent = child
	}
	return step
}

// Search finds a nonempty path from any start to any end. The workspace
// can be reused after the call. Returned segments have their own storage.
func Search[P point, E ~[2]P](workspace *Workspace[P], starts, ends []P, options Options[P]) Result[P, E] {
	if len(starts) == 0 || len(ends) == 0 {
		return Result[P, E]{Status: NoPath}
	}
	if workspace == nil {
		workspace = &Workspace[P]{}
	}
	if workspace.targets == nil {
		workspace.targets = make(map[P]bool)
		workspace.best = make(map[routeState[P]]routeCost)
		workspace.previous = make(map[routeState[P]]routeState[P])
	} else {
		clear(workspace.targets)
		clear(workspace.best)
		clear(workspace.previous)
	}
	targets, best, previous := workspace.targets, workspace.best, workspace.previous
	for _, p := range ends {
		targets[p] = true
	}
	queue := &workspace.queue
	queue.steps = queue.steps[:0]
	serial := 0
	first := coordinate(ends[0])
	left, right, top, bottom := first.X, first.X, first.Y, first.Y
	for _, end := range ends[1:] {
		p := coordinate(end)
		left, right = min(left, p.X), max(right, p.X)
		top, bottom = min(top, p.Y), max(bottom, p.Y)
	}
	estimate := func(at P, length int) int {
		p := coordinate(at)
		dx := max(0, left-p.X, p.X-right)
		dy := max(0, top-p.Y, p.Y-bottom)
		length += min(dx, math.MaxInt-length)
		return length + min(dy, math.MaxInt-length)
	}
	for _, p := range starts {
		state := routeState[P]{p, -1}
		best[state] = routeCost{}
		queue.push(routeStep[P]{state: state, order: serial, estimatedLength: estimate(p, 0)})
		serial++
	}
	visited := 0
	for len(queue.steps) > 0 && visited < options.StateLimit {
		step := queue.pop()
		if best[step.state] != step.cost {
			continue
		}
		visited++
		if visited%64 == 0 && options.Canceled != nil && options.Canceled() {
			return Result[P, E]{Visited: visited, Status: Canceled}
		}
		from := step.state.point
		if targets[from] && step.state.dir >= 0 {
			if options.AcceptLength != nil && !options.AcceptLength(step.cost.length) {
				return Result[P, E]{Visited: visited, Status: OutputLimit}
			}
			result := Result[P, E]{End: from, Segments: make([]E, 0, step.cost.length), Visited: visited, Status: Found}
			current := step.state
			for current.dir >= 0 {
				parent := previous[current]
				a, b := current.point, parent.point
				pa, pb := coordinate(a), coordinate(b)
				if pb.X < pa.X || pb.X == pa.X && pb.Y < pa.Y {
					a, b = b, a
				}
				result.Segments = append(result.Segments, E{a, b})
				current = parent
			}
			result.Start = current.point
			return result
		}
		at := coordinate(from)
		for dir, d := range directions {
			to := P(coordinate{at.X + d.X, at.Y + d.Y})
			if !options.AllowStep(from, to, step.state.dir, dir, targets[to]) {
				continue
			}
			cost := step.cost
			if step.state.dir >= 0 && step.state.dir != dir {
				if cost.bends == 0 {
					cost.firstBend = cost.length
				}
				cost.bends++
			}
			cost.length++
			next := routeState[P]{to, dir}
			if old, exists := best[next]; exists && !cost.less(old) {
				continue
			}
			best[next], previous[next] = cost, step.state
			queue.push(routeStep[P]{state: next, cost: cost, order: serial, estimatedLength: estimate(to, cost.length)})
			serial++
		}
	}
	if visited == options.StateLimit && len(queue.steps) > 0 {
		return Result[P, E]{Visited: visited, Status: StateLimit}
	}
	return Result[P, E]{Visited: visited, Status: NoPath}
}
