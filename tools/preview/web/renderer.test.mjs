import assert from "node:assert/strict";
import test from "node:test";
import { render } from "./renderer.mjs";

test("shared ports stay connected and independent crossings retain a gap", () => {
  function element() {
    return {
      attributes: {},
      children: [],
      setAttribute(name, value) { this.attributes[name] = value; },
      append(...children) { this.children.push(...children); },
    };
  }
  const container = {
    ownerDocument: { createElementNS: element },
    replaceChildren(svg) { this.svg = svg; },
  };
  const points = [
    ["port-v", 2, 3], ["port-h", 2, 3],
    ["top", 2, 0], ["left", 0, 3],
    ["cross-left", 0, 1], ["cross-right", 4, 1],
  ].map(([id, column, row]) => ({ id, column, row }));
  render(container, {
    rows: 100000, columns: 7,
    nodes: [{ id: "target", column: 2, row: 3, width: 2, portPointIds: ["port-v", "port-h"] }],
    points,
    segments: [["top", "port-v"], ["left", "port-h"], ["cross-left", "cross-right"]],
  }, { rowHeight: 37, showGrid: true });
  assert.equal(container.svg.attributes.height, 100000 * 37);
  assert.equal(container.svg.attributes.preserveAspectRatio, "xMinYMin meet");
  assert.ok(container.svg.children.every(group => group.children.length < 20));
  assert.equal(container.svg.attributes.width, 7 * 37);
  const wires = container.svg.children.find(group => group.attributes.class === "grid-wires");
  const segments = wires.children.filter(item => item.attributes.class === "grid-segment");
  const vertical = segments.filter(({ attributes }) => attributes.x1 === 74 && attributes.x2 === 74);
  assert.deepEqual(vertical.map(({ attributes }) => [attributes.y1, attributes.y2]), [[0, 33], [41, 111]]);
  assert.ok(segments.some(({ attributes }) => attributes.x1 === 0 && attributes.y1 === 111 && attributes.x2 === 74 && attributes.y2 === 111));
});
