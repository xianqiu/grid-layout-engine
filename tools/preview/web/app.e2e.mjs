import assert from "node:assert/strict";
import { createRequire } from "node:module";
import test from "node:test";
import { buildCLI, startServer } from "../server/test-server.mjs";

test("preview in Chrome", { timeout: 60_000 }, async t => {
  const { chromium } = createRequire(import.meta.url)("playwright-core");
  const { cli } = await buildCLI(t);
  const base = await startServer(t, [cli]);
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", err => errors.push(err.message));
  page.setDefaultTimeout(8000);
  const ready = name => page.waitForFunction(expected =>
    document.title === expected && !document.querySelector("#rows").disabled, name);
  const nodes = page.locator(".grid-node");
  await page.goto(base);
  for (const kind of ["tree", "dag", "directed-cycle", "undirected"]) {
    if (kind !== "tree") await page.selectOption("#example", kind);
    await ready(kind);
    assert.ok(await nodes.count() > 0, kind);
    assert.ok(await page.locator(".grid-segment").count() > 0, kind);
  }

  // Hold an earlier response until the new selection has rendered.
  const gate = Promise.withResolvers();
  const intercepted = Promise.withResolvers();
  await page.route("**/layout.json?example=dag", async route => {
    intercepted.resolve();
    await gate.promise;
    await route.continue();
  }, { times: 1 });
  await page.selectOption("#example", "dag");
  await intercepted.promise;
  await page.selectOption("#example", "tree");
  await ready("tree");
  gate.resolve();
  await page.waitForLoadState("networkidle");
  assert.equal(await page.title(), "tree");

  const label = "very long label ".repeat(10);
  const upload = (name, data) => page.setInputFiles("#test-file", {
    name, mimeType: "application/json", buffer: Buffer.from(data),
  });
  await upload("custom.json", JSON.stringify({ layoutType: "dag", rowCount: 14,
    nodes: [{ id: "a", label, width: 1 }], edges: [], fixedPositions: { a: [0, 5] } }));
  await ready("custom");
  assert.equal(await nodes.count(), 1);
  assert.equal(await nodes.locator("title").textContent(), label);
  assert.match(await nodes.locator(".grid-node-label").textContent(), /…$/);
  await page.fill("#rows", "9");
  await page.click("#layout-form button");
  await ready("custom");
  assert.equal(await page.inputValue("#rows"), "9");
  await page.reload();
  await ready("custom");
  assert.equal(await page.inputValue("#rows"), "14");
  const previous = await nodes.innerHTML();
  await upload("bad.json", "{");
  await page.waitForFunction(() => document.querySelector("#layout-status").textContent.length > 0);
  assert.equal(await nodes.innerHTML(), previous);
  assert.equal(await page.title(), "custom");
  await upload("large.json", JSON.stringify({ layoutType: "dag", rowCount: 100000,
    nodes: [{ id: "a" }], edges: [], fixedPositions: { a: [0, 99999] } }));
  await ready("large");
  const svg = page.locator("svg.grid-layout");
  const cell = Number(await nodes.locator("rect").getAttribute("height"));
  assert.equal(Number(await svg.getAttribute("height")), 100000 * cell);
  assert.equal(Number(await nodes.locator("rect").getAttribute("y")), 99999 * cell);
  assert.ok(await svg.locator("*").count() < 50);
  assert.deepEqual(errors, []);
});
