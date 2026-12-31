package grid

// Shared geometry values contain no solver search state.
type GridRect struct {
	Column int `json:"column"`
	Row    int `json:"row"`
	Width  int `json:"width"`
	Height int `json:"height,omitempty"`
}

type TreeItem struct {
	ChildIDs []string `json:"childIds"`
}

type TreePort struct {
	NodeID string `json:"nodeId"`
	Port   [2]int `json:"port"`
}

type TreeBranch struct {
	ParentID  string      `json:"parentId"`
	Ports     []TreePort  `json:"ports"`
	GridEdges [][2][2]int `json:"gridEdges"`
}

type CycleGroup struct {
	NodeIDs []string `json:"nodeIds"`
	Column  int      `json:"column"`
	Row     int      `json:"row"`
	Width   int      `json:"width"`
	Height  int      `json:"height"`
}
