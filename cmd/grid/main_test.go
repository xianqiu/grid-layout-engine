package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"grid-layout-engine/internal/protocol"
)

func TestLayoutInputErrors(t *testing.T) {
	const chain = `"nodes":[{"id":"a"},{"id":"b"}],"edges":[{"sourceNodeId":"a","targetNodeId":"b"}]`
	for _, input := range []string{
		"{",
		`{"layoutType":"dag","nodes":[{"id":"a"},{"id":"b"}],"edges":[{"sourceNodeId":"a","targetNodeId":"b"},{"sourceNodeId":"b","targetNodeId":"a"}]}`,
		`{"layoutType":"auto",` + chain + "}",
		`{"layoutType":"tree","nodes":[{"id":"a"},{"id":"b"}],"edges":[]}`,
		`{"layoutType":"tree","nodes":[{"id":"a"},{"id":"b"}],"edges":[{"sourceNodeId":"a","targetNodeId":"b"},{"sourceNodeId":"b","targetNodeId":"a"}]}`,
	} {
		var out, diagnostics bytes.Buffer
		code := run(t.Context(), []string{"layout"}, strings.NewReader(input), &out, &diagnostics)
		var failure struct{ Code, Message string }
		if code != 1 || out.Len() != 0 || json.Unmarshal(diagnostics.Bytes(), &failure) != nil || failure.Code != "invalid_input" || failure.Message == "" {
			t.Fatalf("unexpected response for %s: exit %d, stdout %q, stderr %q", input, code, out.String(), diagnostics.String())
		}
	}
}

func TestLayoutRejectsAlgorithmFlag(t *testing.T) {
	for _, arg := range []string{"--algorithm=compact", "--algorithm=layered"} {
		var out, diagnostics bytes.Buffer
		input := []byte(`{"layoutType":"tree","nodes":[{"id":"root"}],"edges":[]}`)
		if run(t.Context(), []string{"layout", arg}, bytes.NewReader(input), &out, &diagnostics) != 1 ||
			out.Len() != 0 || !bytes.Contains(diagnostics.Bytes(), []byte(`"code":"invalid_input"`)) {
			t.Fatalf("%s: unexpected response: stdout %q, stderr %q", arg, &out, &diagnostics)
		}
	}
}

func TestRunReportsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, diagnostics bytes.Buffer
	if run(ctx, []string{"layout"}, strings.NewReader(""), &out, &diagnostics) != 1 ||
		out.Len() != 0 || !strings.Contains(diagnostics.String(), `"code":"canceled"`) {
		t.Fatalf("unexpected response: stdout %q, stderr %q", out.String(), diagnostics.String())
	}
}

func TestLayoutWithDefaultsAndMetadata(t *testing.T) {
	const input = `{
		"layoutType":"tree","fixedPositions":{},
		"nodes":[{"id":"a","path":"docs/a.md"},{"id":"b","label":"B"}],
		"edges":[
			{"sourceNodeId":"a","targetNodeId":"b","metadata":{"kind":"link"}}
		]
	}`
	var out, diagnostics bytes.Buffer
	code := run(t.Context(), []string{"layout"}, strings.NewReader(input), &out, &diagnostics)
	var result protocol.TreeResponse
	if code != 0 || json.Unmarshal(out.Bytes(), &result) != nil ||
		len(result.Layout.Nodes) != 2 || len(result.Layout.Branches) != 1 || result.TargetRowCount != 15 {
		t.Fatalf("unexpected response %d: stdout %q, stderr %q", code, out.String(), diagnostics.String())
	}
}

func TestVersion(t *testing.T) {
	var out, diag bytes.Buffer
	if run(t.Context(), []string{"--version"}, strings.NewReader(""), &out, &diag) != 0 || out.String() != "grid "+version+"\n" || diag.Len() != 0 {
		t.Fatalf("version %q, stderr %q", out.String(), diag.String())
	}
}

func TestRowOverride(t *testing.T) {
	const input = `{"layoutType":"dag","nodes":[{"id":"a"}],"edges":[],"rowCount":14}`
	for _, tc := range []struct {
		value, source string
		valid         bool
	}{
		{"7", input, true}, {"0", input, false}, {"-1", input, false}, {"1.5", input, false},
		{"7", strings.Replace(input, "14", "14.0", 1), false},
		{"7", strings.Replace(input, "14", "0", 1), false},
	} {
		var out, diag bytes.Buffer
		code := run(t.Context(), []string{"layout", "--rows", tc.value}, strings.NewReader(tc.source), &out, &diag)
		if tc.valid {
			if code != 0 || !strings.Contains(out.String(), `"targetRowCount":7`) {
				t.Fatalf("%s %s", out.String(), diag.String())
			}
		} else if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), `"invalid_input"`) {
			t.Fatalf("%+v: %s", tc, diag.String())
		}
	}
}

func TestDiagnosticMessage(t *testing.T) {
	a, b := errors.New("no layout"), errors.New("resource limit")
	if got := diagnosticMessage(errors.Join(a, b, a)); got != "no layout\nresource limit" {
		t.Fatal(got)
	}
}

func TestLayoutSemanticErrors(t *testing.T) {
	const validCommon = `"layoutType":"dag","rowCount":4,"rowGap":1,"columnGap":2,"nodes":[{"id":"a","width":1}]`
	tests := map[string]string{
		"duplicate node":               `{"layoutType":"dag","nodes":[{"id":"a"},{"id":"a"}],"edges":[]}`,
		"negative gap":                 `{"layoutType":"tree","rowGap":-1,"nodes":[{"id":"a"}],"edges":[]}`,
		"reverse undirected duplicate": `{"layoutType":"undirected","nodes":[{"id":"a"},{"id":"b"}],"edges":[{"sourceNodeId":"a","targetNodeId":"b"},{"sourceNodeId":"b","targetNodeId":"a"}]}`,
		"directed duplicate":           `{"layoutType":"directed-cycle","nodes":[{"id":"a"}],"edges":[{"sourceNodeId":"a","targetNodeId":"a"},{"sourceNodeId":"a","targetNodeId":"a"}]}`,
		"misplaced coordinates":        `{"layoutType":"tree","nodes":[{"id":"a"}],"edges":[],"fixedPositions":{"a":[0,0]}}`,
		"removed layout":               `{"layoutType":"cluster","nodes":[{"id":"a"}],"edges":[]}`,
		"undeclared endpoint":          `{"layoutType":"dag","nodes":[{"id":"a"}],"edges":[{"sourceNodeId":"a","targetNodeId":"missing"}]}`,
		"negative coordinate":          "{" + validCommon + `,"edges":[],"fixedPositions":{"a":[-1,0]}}`,
	}
	for _, field := range []string{
		`"rowPreference":{"min":10,"target":3,"max":12}`,
		`"rowPreference":{"min":8,"target":20,"max":16}`, `"fixedPositions":{"missing":[1,2]}`,
	} {
		tests[field] = `{"layoutType":"dag","nodes":[{"id":"a"}],"edges":[],` + field + "}"
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			var out, diag bytes.Buffer
			code := run(t.Context(), []string{"layout"}, strings.NewReader(input), &out, &diag)
			if code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), `"code":"invalid_input"`) {
				t.Fatalf("input %s: exit %d stdout %s stderr %s", input, code, out.String(), diag.String())
			}
		})
	}
}
