package protocol

import (
	"errors"
	"strings"
	"testing"

	"grid-layout-engine/internal/grid"
)

func TestReadRequestByteLimit(t *testing.T) {
	input := `{"rowCount":1,"nodes":[],"edges":[],"rowGap":0,"columnGap":0,"fixedPositions":{}}`
	if _, err := decodeRequest(strings.NewReader(input), int64(len(input))); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeRequest(strings.NewReader(input+" "), int64(len(input))); !errors.Is(err, grid.ErrInputLimit) {
		t.Fatalf("expected input size error, got %v", err)
	}
}

func TestRejectMalformedRequests(t *testing.T) {
	const validCommon = `"layoutType":"dag","rowCount":4,"rowGap":1,"columnGap":2,"nodes":[{"id":"a","width":1}]`
	tests := map[string]string{
		"duplicate row count":    `{"layoutType":"tree","rowCount":1,"rowCount":2,"nodes":[{"id":"a"}],"edges":[]}`,
		"duplicate type":         `{"layoutType":"dag","layoutType":"tree","nodes":[{"id":"a"}],"edges":[]}`,
		"case variant":           `{"LayoutType":"tree","nodes":[{"id":"a"}],"edges":[]}`,
		"case variant node":      `{"layoutType":"tree","nodes":[{"ID":"a"}],"edges":[]}`,
		"duplicate width":        `{"layoutType":"tree","nodes":[{"id":"a","width":2,"width":1}],"edges":[]}`,
		"missing type":           `{"nodes":[{"id":"a"}],"edges":[]}`,
		"duplicate edge field":   `{"layoutType":"dag","nodes":[{"id":"a"},{"id":"b"}],"edges":[{"sourceNodeId":"a","targetNodeId":"b","targetNodeId":"b"}]}`,
		"duplicate position":     "{" + validCommon + `,"edges":[],"fixedPositions":{"a":[0,0],"a":[1,0]}}`,
		"escaped duplicate":      `{"layoutType":"dag","nodes":[{"id":"a","\u0069d":"b"}],"edges":[]}`,
		"unsupported groups":     `{"layoutType":"tree","nodes":[{"id":"a"}],"edges":[],"groups":[["a"]]}`,
		"duplicate preference":   `{"layoutType":"tree","nodes":[{"id":"a"}],"edges":[],"rowPreference":{"min":1,"target":2,"max":4,"min":2}}`,
		"missing edges":          `{"layoutType":"tree","nodes":[{"id":"a"}]}`,
		"incomplete coordinates": "{" + validCommon + `,"edges":[],"fixedPositions":{"a":[0]}}`,
		"extra coordinates":      "{" + validCommon + `,"edges":[],"fixedPositions":{"a":[0,1,2]}}`,
		"null coordinate":        "{" + validCommon + `,"edges":[],"fixedPositions":{"a":[0,null]}}`,
		"old coordinate object":  "{" + validCommon + `,"edges":[],"fixedPositions":{"a":{"x":0,"y":1}}}`,
		"both width fields":      `{"layoutType":"tree","rowCount":3,"edges":[],"fixedPositions":{},"rowGap":0,"columnGap":0,"nodes":[{"id":"a","width":2,"minWidth":1}]}`,
		"null width":             `{"layoutType":"tree","rowCount":3,"edges":[],"fixedPositions":{},"rowGap":0,"columnGap":0,"nodes":[{"id":"a","width":null}]}`,
		"zero minimum width":     `{"layoutType":"tree","rowCount":3,"edges":[],"fixedPositions":{},"rowGap":0,"columnGap":0,"nodes":[{"id":"a","minWidth":0}]}`,
		"missing nodes":          `{"layoutType":"tree","edges":[]}`,
	}
	for _, field := range []string{`"rowCounnt":14`, `"rowCount":14.0`} {
		tests[field] = `{"layoutType":"dag","nodes":[{"id":"a"}],"edges":[],` + field + "}"
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			req, err := Read(strings.NewReader(input))
			if err == nil {
				_, err = req.Prepare()
			}
			if err == nil {
				t.Fatalf("accepted malformed request %s", input)
			}
		})
	}
}
