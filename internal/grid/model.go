// Package grid defines the shared grid layout data model.
package grid

type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// GridPoint describes a solver coordinate.
type GridPoint interface {
	~struct {
		X int `json:"x"`
		Y int `json:"y"`
	}
}

type Node struct {
	ID       string `json:"id"`
	Width    int    `json:"width,omitempty"`
	MinWidth int    `json:"minWidth,omitempty"`
}

// Edge requests a connection between U and V, in either direction.
type Edge struct {
	U string `json:"u"`
	V string `json:"v"`
}

type Input struct {
	Rows           int              `json:"rows"`
	Nodes          []Node           `json:"nodes"`
	Edges          []Edge           `json:"edges"`
	ColumnGap      int              `json:"columnGap"`
	RowGap         int              `json:"rowGap"`
	FixedPositions map[string]Point `json:"fixedPositions"`
}

type GridEdge [2]Point

type Line struct {
	A Point      `json:"a"`
	B Point      `json:"b"`
	S []GridEdge `json:"s"`
}

// Lines follow the input edge order. A and B correspond to U and V.
type Layout struct {
	Widths    map[string]int   `json:"widths"`
	Positions map[string]Point `json:"positions"`
	Lines     []Line           `json:"lines"`
}

// OutputSegments counts the segments written to the result, including shared
// prefixes once for each wire that emits them.
func (l Layout) OutputSegments() int {
	total := 0
	for _, line := range l.Lines {
		total += len(line.S)
	}
	return total
}
