// Package treefold computes grid layouts for rooted trees.
package treefold

import (
	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/gridroute"
)

type (
	Input          = grid.Input
	Point          = grid.Point
	Node           = grid.Node
	Edge           = grid.Edge
	GridEdge       = grid.GridEdge
	RowPreference  = grid.RowPreference
	searchBudget   = gridroute.Budget
	routingGrid    = gridroute.Router[Point, GridEdge]
	wireDirections = gridroute.WireDirections
)

var (
	ErrInputLimit    = grid.ErrInputLimit
	ErrInvalidInput  = grid.ErrInvalidInput
	ErrNoLayoutFound = grid.ErrNoLayoutFound
	ErrResourceLimit = grid.ErrResourceLimit
)

const (
	wireHorizontal = gridroute.Horizontal
	wireVertical   = gridroute.Vertical
)

var (
	wireDirectionMasks = gridroute.DirectionMasks
	directions         = [...]Point{{X: 1}, {Y: -1}, {Y: 1}, {X: -1}}
)

func newRouteWorkspace() *gridroute.Workspace[Point] { return &gridroute.Workspace[Point]{} }

func addRouterNodes(router *routingGrid, input Input, positions map[string]Point, widths map[string]int) map[string]int {
	ids := make([]string, len(input.Nodes))
	for i, node := range input.Nodes {
		ids[i] = node.ID
	}
	return router.AddNodes(ids, positions, widths)
}

func wireDirection(a, b Point) wireDirections { return gridroute.WireDirection(a, b) }

func gridEdge(a, b Point) GridEdge { return grid.OrderedSegment[Point, GridEdge](a, b) }

func abs(n int) int { return max(n, -n) }

func independentCrossing(a, b wireDirections) bool { return gridroute.IndependentCrossing(a, b) }

func lessPoint(a, b Point) bool { return a.X < b.X || a.X == b.X && a.Y < b.Y }
