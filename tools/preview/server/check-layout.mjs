import assert from "node:assert/strict";

// Compare unit grid edges, independent of how the renderer compacts straight runs.
export function checkLayout(layout, result, input) {
  const expected = result.layout;
  assert.equal(layout.rows, expected.rows);
  assert.equal(layout.columns, expected.columns);
  assert.equal(layout.targetRowCount, result.targetRowCount);
  assert.deepEqual(layout.warnings, result.warnings ?? []);
  assert.deepEqual(layout.cycleGroups, expected.cycleGroups ?? []);
  assert.deepEqual(layout.nodes.map(n => n.id).sort(), Object.keys(expected.nodes).sort());
  const labels = new Map(input.nodes.map(n => [n.id, n.label ?? n.id]));
  const points = new Map(layout.points.map(p => [p.id, [p.column, p.row]]));
  assert.equal(points.size, layout.points.length);
  for (const [x, y] of points.values()) {
    assert.ok(Number.isSafeInteger(x) && x >= 0 && x <= layout.columns);
    assert.ok(Number.isSafeInteger(y) && y >= 0 && y <= layout.rows);
  }
  const ports = new Map(input.nodes.map(n => [n.id, new Set()]));
  const edges = new Set();
  const key = (a, b) => [a.join(","), b.join(",")].sort().join(":");
  for (const wire of expected.branches ?? expected.edges) {
    for (const [a, b] of wire.gridEdges) edges.add(key(a, b));
    for (const { nodeId, port } of wire.ports ?? [
      { nodeId: wire.sourceNodeId, port: wire.sourcePort },
      { nodeId: wire.targetNodeId, port: wire.targetPort },
    ]) ports.get(nodeId).add(port.join(","));
  }
  for (const { id, row, column, width, label, portPointIds } of layout.nodes) {
    assert.deepEqual({ row, column, width }, expected.nodes[id], id);
    assert.equal(label, labels.get(id));
    assert.deepEqual(new Set(portPointIds.map(p => points.get(p).join(","))), ports.get(id), id);
  }
  for (const [u, v] of layout.segments) {
    let [x, y] = points.get(u);
    const [endX, endY] = points.get(v);
    assert.ok((x === endX) !== (y === endY), "expected nonempty orthogonal segment");
    const dx = Math.sign(endX - x), dy = Math.sign(endY - y);
    while (x !== endX || y !== endY) {
      const edge = key([x, y], [x + dx, y + dy]);
      assert.ok(edges.delete(edge), "unexpected or repeated edge " + edge);
      x += dx;
      y += dy;
    }
  }
  assert.deepEqual(edges, new Set(), "missing wire edges");
}
