// Package graph provides directed graph utilities independently of layout.
package graph

import (
	"cmp"
	"container/heap"
	"context"
	"errors"
	"fmt"
	"slices"

	"grid-layout-engine/internal/limits"
)

type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Graph struct {
	Nodes []string `json:"nodes"`
	Edges []Edge   `json:"edges"`
}

var ErrReductionLimit = errors.New("directed graph reduction exceeded its work limit")

var ErrCycle = errors.New("directed graph contains a cycle")

// TopologicalSort returns a zero-based index for each node.
func TopologicalSort(ctx context.Context, g Graph) (map[string]int, error) {
	order, _, err := topologicalOrder(ctx, g)
	if err != nil {
		return nil, err
	}
	return topologicalIndices(order), nil
}

func topologicalOrder(ctx context.Context, g Graph) ([]string, map[string][]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	degrees := make(map[string]int, len(g.Nodes))
	children := make(map[string][]string, len(g.Nodes))
	inputIndex := make(map[string]int, len(g.Nodes))
	for i, node := range g.Nodes {
		if _, exists := degrees[node]; node == "" || exists {
			return nil, nil, fmt.Errorf("invalid or repeated node %q", node)
		}
		degrees[node] = 0
		inputIndex[node] = i
	}
	seen := make(map[Edge]bool, len(g.Edges))
	for _, edge := range g.Edges {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		_, from := degrees[edge.From]
		_, to := degrees[edge.To]
		if !from || !to || seen[edge] {
			return nil, nil, fmt.Errorf("invalid or repeated edge %q → %q", edge.From, edge.To)
		}
		seen[edge] = true
		children[edge.From] = append(children[edge.From], edge.To)
		degrees[edge.To]++
	}
	order := make([]string, 0, len(g.Nodes))
	var ready readyNodes
	for i, node := range g.Nodes {
		if degrees[node] == 0 {
			ready = append(ready, i)
		}
	}
	heap.Init(&ready)
	for ready.Len() > 0 {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		node := g.Nodes[heap.Pop(&ready).(int)]
		order = append(order, node)
		for _, child := range children[node] {
			degrees[child]--
			if degrees[child] == 0 {
				heap.Push(&ready, inputIndex[child])
			}
		}
	}
	if len(order) != len(g.Nodes) {
		return nil, children, ErrCycle
	}
	return order, children, nil
}

type readyNodes []int

func (q readyNodes) Len() int           { return len(q) }
func (q readyNodes) Less(i, j int) bool { return q[i] < q[j] }
func (q readyNodes) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *readyNodes) Push(value any)    { *q = append(*q, value.(int)) }
func (q *readyNodes) Pop() any {
	last := len(*q) - 1
	value := (*q)[last]
	*q = (*q)[:last]
	return value
}

func topologicalIndices(order []string) map[string]int {
	index := make(map[string]int, len(order))
	for i, node := range order {
		index[node] = i
	}
	return index
}

func reduceDAG(ctx context.Context, g Graph, order []string, children map[string][]string, index map[string]int) (Graph, error) {
	redundant := make(map[Edge]bool)
	remaining := limits.ReductionWork
	// The source's index plus one identifies its traversal in the reused table.
	reached := make([]int, len(order))
	var stack []string
	for source, node := range order {
		generation := source + 1
		if err := ctx.Err(); err != nil {
			return Graph{}, err
		}
		next := children[node]
		if len(next) < 2 {
			continue
		}
		slices.SortFunc(next, func(a, b string) int { return cmp.Compare(index[a], index[b]) })
		lastTarget := index[next[len(next)-1]]
		for _, target := range next {
			targetIndex := index[target]
			if reached[targetIndex] == generation {
				redundant[Edge{node, target}] = true
				continue
			}
			// Nothing past the last direct successor can reach any
			// direct successor in topological order.
			if targetIndex == lastTarget {
				break
			}
			stack = append(stack[:0], target)
			reached[targetIndex] = generation
			for len(stack) > 0 {
				if err := ctx.Err(); err != nil {
					return Graph{}, err
				}
				last := len(stack) - 1
				current := stack[last]
				stack = stack[:last]
				remaining -= 1 + len(children[current])
				if remaining < 0 {
					return Graph{}, ErrReductionLimit
				}
				for _, child := range children[current] {
					childIndex := index[child]
					if childIndex <= lastTarget && reached[childIndex] != generation {
						reached[childIndex] = generation
						stack = append(stack, child)
					}
				}
			}
		}
	}
	result := Graph{Nodes: slices.Clone(g.Nodes), Edges: make([]Edge, 0, len(g.Edges))}
	for _, edge := range g.Edges {
		if !redundant[edge] {
			result.Edges = append(result.Edges, edge)
		}
	}
	return result, ctx.Err()
}

// ReduceAcyclic returns the exact transitive reduction and its topological
// node indices. Cycles are rejected.
func ReduceAcyclic(ctx context.Context, g Graph) (Graph, map[string]int, error) {
	order, children, err := topologicalOrder(ctx, g)
	if err != nil {
		return Graph{}, nil, err
	}
	index := topologicalIndices(order)
	result, err := reduceDAG(ctx, g, order, children, index)
	if err != nil {
		return Graph{}, nil, err
	}
	return result, index, nil
}
