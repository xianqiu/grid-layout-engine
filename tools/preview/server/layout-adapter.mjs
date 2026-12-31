export function drawingLayout(output, inputNodes = []) {
  const layout = output?.layout;
  if (!layout?.nodes || (!Array.isArray(layout.branches) && !Array.isArray(layout.edges))) {
    throw new Error("Expected a solved grid layout");
  }
  const wires = layout.branches ?? dagWires(layout.edges);
  const labels = new Map(inputNodes.map(node => [node.id, node.label ?? node.id]));
  const nodes = Object.entries(output.layout.nodes).map(([id, rect]) => ({
    id, label: labels.get(id) ?? id, ...rect, portPointIds: [],
  }));
  return {
    rows: output.layout.rows, columns: output.layout.columns, targetRowCount: output.targetRowCount,
    warnings: output.warnings ?? [], nodes, ...layoutWires(wires, nodes),
    cycleGroups: layout.cycleGroups ?? [],
  };
}

// Merge paths only when they share a grid edge. A crossing alone does
// not connect independent wires, even when they have the same source.
function dagWires(edges) {
  const parents = edges.map((_, i) => i);
  function root(i) {
    while (parents[i] !== i) {
      parents[i] = parents[parents[i]];
      i = parents[i];
    }
    return i;
  }
  function edgeKey([a, b]) {
    const [p, q] = [a.join(","), b.join(",")].sort();
    return `${p}:${q}`;
  }
  const owners = new Map();
  for (const [i, edge] of edges.entries()) {
    for (const segment of edge.gridEdges) {
      const key = JSON.stringify([edge.sourceNodeId, edgeKey(segment)]);
      if (owners.has(key)) parents[root(i)] = root(owners.get(key));
      else owners.set(key, i);
    }
  }
  const groups = new Map();
  for (const [i, edge] of edges.entries()) {
    const id = root(i);
    if (!groups.has(id)) groups.set(id, { ports: new Map(), gridEdges: new Map() });
    const group = groups.get(id);
    for (const [nodeId, port] of [[edge.sourceNodeId, edge.sourcePort], [edge.targetNodeId, edge.targetPort]]) {
      group.ports.set(JSON.stringify([nodeId, port]), { nodeId, port });
    }
    for (const segment of edge.gridEdges) group.gridEdges.set(edgeKey(segment), segment);
  }
  return [...groups.values()].map(group => ({
    ports: [...group.ports.values()],
    gridEdges: [...group.gridEdges.values()],
  }));
}

function layoutWires(wires, nodes) {
  const byId = new Map(nodes.map(node => [node.id, node]));
  const points = [];
  const segments = [];
  for (const [index, wire] of wires.entries()) {
    const graph = new Map();
    function vertex([column, row]) {
      const key = `${column},${row}`;
      if (!graph.has(key)) graph.set(key, { id: JSON.stringify([index, key]), column, row, neighbors: [] });
      return graph.get(key);
    }
    for (const [a, b] of wire.gridEdges) {
      const u = vertex(a);
      const v = vertex(b);
      u.neighbors.push(v);
      v.neighbors.push(u);
    }
    const ports = new Set();
    for (const { nodeId, port } of wire.ports) {
      const point = vertex(port);
      ports.add(point);
      byId.get(nodeId).portPointIds.push(point.id);
    }
    function boundary(point) {
      if (ports.has(point) || point.neighbors.length !== 2) return true;
      const [a, b] = point.neighbors;
      return a.column !== b.column && a.row !== b.row;
    }
    const visited = new Map();
    for (const point of graph.values()) {
      if (!boundary(point)) continue;
      points.push({ id: point.id, column: point.column, row: point.row });
      for (const neighbor of point.neighbors) {
        if (visited.get(point)?.has(neighbor)) continue;
        let previous = point;
        let current = neighbor;
        while (!boundary(current)) {
          const next = current.neighbors.find(candidate => candidate !== previous);
          previous = current;
          current = next;
        }
        if (!visited.has(current)) visited.set(current, new Set());
        visited.get(current).add(previous);
        segments.push([point.id, current.id]);
      }
    }
  }
  return { points, segments };
}
