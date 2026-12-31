package treefold

import "grid-layout-engine/internal/grid"

type TreeItem = grid.TreeItem
type TreePort = grid.TreePort
type TreeBranch = grid.TreeBranch
type TreeRect = grid.GridRect

type treeConnection struct {
	ParentID string
	ChildID  string
}

type TreePlacement struct {
	Nodes    map[string]TreeRect `json:"nodes"`
	Groups   map[string]TreeRect `json:"groups"`
	Columns  int                 `json:"columns"`
	Rows     int                 `json:"rows"`
	Branches []TreeBranch        `json:"branches"`
	unrouted []treeConnection
}

type TreeView struct {
	usesTracks    bool
	orderedTracks bool
	RootID        string              `json:"rootId"`
	Tree          map[string]TreeItem `json:"tree"`
	Layout        TreePlacement       `json:"layout"`
}

// TreeViewMetrics measures a valid tree layout. Grid edges shared by siblings
// are stored once. Bends are counted along each parent-to-child path.
type TreeViewMetrics struct {
	Rows, Columns, GridEdges, Bends int
	OneSidedBranches                int
}
