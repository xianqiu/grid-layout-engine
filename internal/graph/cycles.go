package graph

import (
	"context"
	"errors"
)

// StronglyConnectedComponents returns components in topological order.
// Members of a component retain their input order.
func StronglyConnectedComponents(ctx context.Context, g Graph) ([][]string, error) {
	_, forward, err := topologicalOrder(ctx, g)
	if err != nil && !errors.Is(err, ErrCycle) {
		return nil, err
	}
	ids, count := strongComponents(ctx, g.Nodes, forward)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	groups := make([][]string, count)
	for _, node := range g.Nodes {
		i := count - 1 - ids[node]
		groups[i] = append(groups[i], node)
	}
	return groups, nil
}

func strongComponents(ctx context.Context, nodes []string, children map[string][]string) (map[string]int, int) {
	index := make(map[string]int, len(nodes))
	low := make(map[string]int, len(nodes))
	groups := make(map[string]int, len(nodes))
	stack := make([]string, 0, len(nodes))
	count := 0
	var visit func(string)
	visit = func(node string) {
		if ctx.Err() != nil {
			return
		}
		index[node] = len(index)
		low[node] = index[node]
		stack = append(stack, node)
		for _, child := range children[node] {
			if _, visited := index[child]; !visited {
				visit(child)
				if ctx.Err() != nil {
					return
				}
				low[node] = min(low[node], low[child])
			} else if _, finished := groups[child]; !finished {
				low[node] = min(low[node], index[child])
			}
		}
		if low[node] == index[node] {
			for {
				last := len(stack) - 1
				member := stack[last]
				stack = stack[:last]
				groups[member] = count
				if member == node {
					break
				}
			}
			count++
		}
	}
	for _, node := range nodes {
		if ctx.Err() != nil {
			break
		}
		if _, visited := index[node]; !visited {
			visit(node)
		}
	}
	return groups, count
}
