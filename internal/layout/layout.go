// Package layout coordinates the grid solvers and exposes completed views.
package layout

import "grid-layout-engine/internal/grid"

type Job struct {
	Kind       string
	Input      grid.Input
	Preference grid.RowPreference
}

func (j Job) TargetRows() int {
	if j.Input.Rows != 0 {
		return j.Input.Rows
	}
	return j.Preference.Target
}

type GridWire struct {
	SourceNodeID string      `json:"sourceNodeId"`
	TargetNodeID string      `json:"targetNodeId"`
	SourcePort   [2]int      `json:"sourcePort"`
	TargetPort   [2]int      `json:"targetPort"`
	GridEdges    [][2][2]int `json:"gridEdges"`
}

type GridView struct {
	Rows    int                      `json:"rows"`
	Columns int                      `json:"columns"`
	Nodes   map[string]grid.GridRect `json:"nodes"`
	Edges   []GridWire               `json:"edges"`
}

type TreePlacement struct {
	Nodes    map[string]grid.GridRect `json:"nodes"`
	Groups   map[string]grid.GridRect `json:"groups"`
	Columns  int                      `json:"columns"`
	Rows     int                      `json:"rows"`
	Branches []grid.TreeBranch        `json:"branches"`
}

type TreeView struct {
	RootID string                   `json:"rootId"`
	Tree   map[string]grid.TreeItem `json:"tree"`
	Layout TreePlacement            `json:"layout"`
}

type DirectedCycleView struct {
	GridView
	CycleGroups []grid.CycleGroup `json:"cycleGroups"`
}

type Warning struct {
	Code        string `json:"code"`
	Metric      string `json:"metric,omitempty"`
	Actual      int    `json:"actual,omitempty"`
	Recommended int    `json:"recommended,omitempty"`
	Message     string `json:"message"`
}

type View interface {
	CanvasRows() int
}

func (v GridView) CanvasRows() int { return v.Rows }
func (v TreeView) CanvasRows() int { return v.Layout.Rows }

type Result struct {
	Kind       string
	TargetRows int
	View       View
	Warnings   []Warning
}
