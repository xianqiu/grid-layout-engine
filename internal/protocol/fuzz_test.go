package protocol

import (
	"bytes"
	"encoding/json"
	"testing"
)

func FuzzRead(f *testing.F) {
	f.Add([]byte(`{"layoutType":"dag","nodes":[{"id":"a"}],"edges":[],"fixedPositions":{"a":[1,2]}}`))
	f.Add([]byte(`{"nodes":[],"edges":[],"edges":[]}`))
	f.Add([]byte("{"))
	f.Fuzz(func(t *testing.T, data []byte) {
		req, err := Read(bytes.NewReader(data))
		if err != nil {
			return
		}
		if !json.Valid(data) {
			t.Fatal("accepted invalid JSON")
		}
		job, err := req.Prepare()
		if err == nil && (len(job.Input.Nodes) != len(req.Nodes) || len(job.Input.Edges) != len(req.Edges) || len(job.Input.FixedPositions) != len(req.FixedPositions)) {
			t.Fatal("preparation changed graph cardinality")
		}
	})
}
