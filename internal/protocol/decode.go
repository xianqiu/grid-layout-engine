package protocol

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"grid-layout-engine/internal/grid"
)

// Decode keys before assigning values: encoding/json's struct decoder accepts
// case-insensitive matches and silently overwrites duplicate fields.
func objectFields(data []byte, field func(string, *json.Decoder) error) error {
	d := json.NewDecoder(bytes.NewReader(data))
	token, err := d.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return fmt.Errorf("expected a JSON object")
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		name := key.(string)
		if seen[name] {
			return fmt.Errorf("duplicate field %q", name)
		}
		seen[name] = true
		if err := field(name, d); err != nil {
			return fmt.Errorf("field %q: %w", name, err)
		}
	}
	_, err = d.Token()
	return err
}

func fields(data []byte, known map[string]any, metadata bool) error {
	return objectFields(data, func(name string, d *json.Decoder) error {
		if dst, ok := known[name]; ok {
			return d.Decode(dst)
		}
		if metadata {
			for reserved := range known {
				if strings.EqualFold(reserved, name) {
					return fmt.Errorf("use %q", reserved)
				}
			}
			var ignored json.RawMessage
			return d.Decode(&ignored)
		}
		return fmt.Errorf("unknown field")
	})
}

func (req *Request) UnmarshalJSON(data []byte) error {
	return fields(data, map[string]any{
		"layoutType": &req.LayoutType, "rowCount": &req.RowCount, "rowPreference": &req.RowPreference,
		"nodes": &req.Nodes, "edges": &req.Edges, "columnGap": &req.ColumnGap, "rowGap": &req.RowGap,
		"fixedPositions": &req.FixedPositions,
	}, false)
}

func (node *RequestedNode) UnmarshalJSON(data []byte) error {
	return fields(data, map[string]any{"id": &node.ID, "width": &node.Width, "minWidth": &node.MinWidth}, true)
}

func (edge *DirectedEdge) UnmarshalJSON(data []byte) error {
	return fields(data, map[string]any{"sourceNodeId": &edge.SourceNodeID, "targetNodeId": &edge.TargetNodeID}, true)
}

type rowPreference grid.RowPreference

func (p *rowPreference) UnmarshalJSON(data []byte) error {
	return fields(data, map[string]any{"min": &p.Min, "target": &p.Target, "max": &p.Max}, false)
}

type fixedPositions map[string][]*int

func (p *fixedPositions) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*p = nil
		return nil
	}
	positions := fixedPositions{}
	err := objectFields(data, func(id string, d *json.Decoder) error {
		var pair []*int
		if err := d.Decode(&pair); err != nil {
			return err
		}
		positions[id] = pair
		return nil
	})
	*p = positions
	return err
}
