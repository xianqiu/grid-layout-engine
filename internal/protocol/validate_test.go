package protocol

import (
	"testing"

	"grid-layout-engine/internal/grid"
	"grid-layout-engine/internal/layout"
)

func TestResponseContract(t *testing.T) {
	job := layout.Job{Kind: "dag", Input: grid.Input{Rows: 1, Nodes: []grid.Node{{ID: "a"}}}}
	const response = `{"layoutType":"dag","targetRowCount":1,"layout":{"rows":3,"columns":1,"nodes":{"a":{"row":2,"column":0,"width":1}},"edges":[]}`
	const fallback = `{"code":"row_count_fallback","metric":"rowCount","recommended":1,"actual":3,"message":"using 3 rows"}`
	for _, tc := range []struct {
		name, raw string
		valid     bool
	}{
		{"fallback", response + `,"warnings":[` + fallback + "]}", true},
		{"missing fallback", response + "}", false},
		{"duplicate fallback", response + `,"warnings":[` + fallback + "," + fallback + "]}", false},
		{"missing type", `{"targetRowCount":1,"layout":{"rows":1,"nodes":{"a":{"row":0,"column":0,"width":1}},"edges":[]}}`, false},
		{"wrong target", `{"layoutType":"dag","targetRowCount":2,"layout":{"rows":2,"nodes":{"a":{"row":0,"column":0,"width":1}},"edges":[]}}`, false},
		{"spurious fallback", `{"layoutType":"dag","targetRowCount":1,"layout":{"rows":1,"nodes":{"a":{"row":0,"column":0,"width":1}},"edges":[]},"warnings":[` + fallback + "]}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeGraphResponse(job, []byte(tc.raw))
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, err=%v", tc.valid, err)
			}
		})
	}
}

func TestNodeCoordinatesRequired(t *testing.T) {
	for _, tc := range []struct {
		rect  string
		valid bool
	}{
		{`{"column":0,"row":0,"width":1}`, true},
		{`{"width":1}`, false},
		{`{"column":0,"width":1}`, false},
		{`{"row":0,"width":1}`, false},
		{`{"row":null,"column":0,"width":1}`, false},
	} {
		job := layout.Job{Kind: "dag", Input: grid.Input{Rows: 1, Nodes: []grid.Node{{ID: "a"}}}}
		body := `"rows":1,"columns":1,"nodes":{"a":` + tc.rect + `}`
		_, graphErr := DecodeGraphResponse(job, []byte(`{"layoutType":"dag","targetRowCount":1,"layout":{`+body+`,"edges":[]}}`))
		job.Kind = "tree"
		_, treeErr := DecodeTreeResponse(job, []byte(`{"layoutType":"tree","targetRowCount":1,"rootId":"a","tree":{"a":{"childIds":[]}},"layout":{`+body+`,"branches":[],"groups":{}}}`))
		if (graphErr == nil) != tc.valid || (treeErr == nil) != tc.valid {
			t.Errorf("%s: graph=%v tree=%v", tc.rect, graphErr, treeErr)
		}
	}
}
