// Package limits defines the resource envelope shared by the CLI and solver.
package limits

const (
	Nodes         = 10_000
	DirectedEdges = 100_000
	LayoutEdges   = 50_000
	RequestBytes  = 16 << 20
	GridEdges     = 512 << 10
	ReductionWork = 24_000_000
	PathStates    = 4_096
)
