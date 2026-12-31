package graph

// WeakComponents maps each node to its component, ignoring edge direction.
// The graph must have unique node IDs and declared edge endpoints.
func WeakComponents(g Graph) map[string]int {
	group := make(map[string]int, len(g.Nodes))
	for i, node := range g.Nodes {
		group[node] = i
	}
	parent := make([]int, len(g.Nodes))
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for _, edge := range g.Edges {
		u, v := root(group[edge.From]), root(group[edge.To])
		parent[v] = u
	}
	for _, node := range g.Nodes {
		group[node] = root(group[node])
	}
	return group
}
