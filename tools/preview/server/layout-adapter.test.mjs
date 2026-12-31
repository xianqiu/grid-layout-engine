import assert from "node:assert/strict";
import test from "node:test";
import { drawingLayout } from "./layout-adapter.mjs";

test("cycle paths and groups retain original coordinates", () => {
  const layout = drawingLayout({
    layoutType: "directed-cycle",
    layout: {
      rows: 10, columns: 2,
      nodes: { a: { column: 0, row: 4, width: 2 } },
      cycleGroups: [{ nodeIds: ["a"], column: 0, row: 4, width: 2, height: 1 }],
      edges: [{
        sourceNodeId: "a", targetNodeId: "a", sourcePort: [0, 4], targetPort: [2, 4],
        gridEdges: [[[0, 4], [0, 3]], [[0, 3], [1, 3]], [[1, 3], [2, 3]], [[2, 3], [2, 4]]],
      }],
    },
  });
  assert.equal(layout.rows, 10);
  assert.equal(layout.segments.length, 3);
  assert.equal(layout.nodes[0].row, 4);
  assert.equal(layout.cycleGroups[0].row, 4);
});

test("a shared prefix forms one fork while a crossing remains independent", () => {
  const wire = (sourceNodeId, targetNodeId, path) => ({
    sourceNodeId, targetNodeId, sourcePort: path[0], targetPort: path.at(-1),
    gridEdges: path.slice(1).map((p, i) => [path[i], p]),
  });
  const nodes = Object.fromEntries(["a", "b", "c", "d", "e"].map(id => [id, {}]));
  const layout = drawingLayout({ layout: { nodes, edges: [
    wire("a", "b", [[0, 2], [1, 2], [2, 2], [3, 2], [4, 2]]),
    wire("a", "c", [[0, 2], [1, 2], [1, 3], [1, 4]]),
    wire("d", "e", [[3, 0], [3, 1], [3, 2], [3, 3], [3, 4]]),
  ] } });
  const fork = layout.points.find(p => p.column === 1 && p.row === 2);
  assert.ok(fork);
  assert.equal(layout.segments.filter(pair => pair.includes(fork.id)).length, 3);
  assert.equal(layout.points.some(p => p.column === 3 && p.row === 2), false);
  assert.equal(layout.segments.length, 4);
  assert.equal(layout.nodes.find(n => n.id === "a").portPointIds.length, 1);
});
