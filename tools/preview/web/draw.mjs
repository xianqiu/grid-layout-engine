import { render } from "./renderer.mjs";
import { cellWidth, labelPadding, maxLabelWidth } from "./metrics.mjs";

function fitLabels(container) {
  const graphemes = new Intl.Segmenter(undefined, { granularity: "grapheme" });
  for (const node of container.querySelectorAll(".grid-node")) {
    const text = node.querySelector(".grid-node-label");
    const full = text.textContent;
    const title = container.ownerDocument.createElementNS("http://www.w3.org/2000/svg", "title");
    title.textContent = full;
    node.prepend(title);
    const nodeWidth = Number(node.querySelector("rect").getAttribute("width"));
    const available = Math.min(maxLabelWidth, nodeWidth - labelPadding);
    if (text.getComputedTextLength() <= available) continue;

    const characters = Array.from(graphemes.segment(full), part => part.segment);
    let low = 0;
    let high = characters.length;
    while (low < high) {
      const count = Math.ceil((low + high) / 2);
      text.textContent = characters.slice(0, count).join("") + "…";
      if (text.getComputedTextLength() <= available) low = count;
      else high = count - 1;
    }
    text.textContent = characters.slice(0, low).join("") + "…";
  }
}

export function drawLayout(container, layout) {
  render(container, layout, { rowHeight: cellWidth, showGrid: true });
  fitLabels(container);
}
