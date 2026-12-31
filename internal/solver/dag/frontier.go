package dag

import "container/heap"

type dagReady struct {
	nodes []int
	plan  dagPlan
}

func (q dagReady) Len() int { return len(q.nodes) }
func (q dagReady) Less(i, j int) bool {
	a, b := q.nodes[i], q.nodes[j]
	change := func(n int) int { return len(q.plan.outgoing[n]) - len(q.plan.incoming[n]) }
	if change(a) != change(b) {
		return change(a) < change(b)
	}
	if q.plan.ranks[a] != q.plan.ranks[b] {
		return q.plan.ranks[a] > q.plan.ranks[b]
	}
	return a < b
}
func (q dagReady) Swap(i, j int) { q.nodes[i], q.nodes[j] = q.nodes[j], q.nodes[i] }
func (q *dagReady) Push(x any)   { q.nodes = append(q.nodes, x.(int)) }
func (q *dagReady) Pop() any     { n := len(q.nodes) - 1; x := q.nodes[n]; q.nodes = q.nodes[:n]; return x }

// Batch ready nodes to favor edges that close the live frontier. Unlike
// longest-path ranks, batches can interleave independent dependency chains.
func (p dagPlan) frontierLayers(batchSize int) [][]int {
	q := dagReady{plan: p}
	degrees := make([]int, len(p.ranks))
	for node, incoming := range p.incoming {
		degrees[node] = len(incoming)
		if len(incoming) == 0 {
			q.nodes = append(q.nodes, node)
		}
	}
	heap.Init(&q)
	layers := make([][]int, 0)
	for q.Len() != 0 {
		batch := make([]int, min(batchSize, q.Len()))
		for i := range batch {
			batch[i] = heap.Pop(&q).(int)
		}
		layers = append(layers, batch)
		for _, node := range batch {
			for _, j := range p.outgoing[node] {
				child := p.index[p.input.Edges[j].V]
				degrees[child]--
				if degrees[child] == 0 {
					heap.Push(&q, child)
				}
			}
		}
	}
	return layers
}
