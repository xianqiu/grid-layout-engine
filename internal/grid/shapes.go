package grid

// NodeShape and EdgeShape describe solver node and edge constraints.
type NodeShape interface {
	~struct {
		ID       string `json:"id"`
		Width    int    `json:"width,omitempty"`
		MinWidth int    `json:"minWidth,omitempty"`
	}
}

type EdgeShape interface {
	~struct {
		U string `json:"u"`
		V string `json:"v"`
	}
}

type Segment[P GridPoint] interface{ ~[2]P }

type Path[P GridPoint, E Segment[P]] struct {
	A P   `json:"a"`
	B P   `json:"b"`
	S []E `json:"s"`
}

type LineShape[P GridPoint, E Segment[P]] interface {
	~struct {
		A P   `json:"a"`
		B P   `json:"b"`
		S []E `json:"s"`
	}
}

// OrderedSegment returns a grid edge with endpoints in coordinate order.
func OrderedSegment[P GridPoint, E Segment[P]](a, b P) E {
	x, y := Point(a), Point(b)
	if y.X < x.X || y.X == x.X && y.Y < x.Y {
		return E{b, a}
	}
	return E{a, b}
}
