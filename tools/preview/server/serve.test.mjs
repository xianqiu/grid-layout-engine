import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import test from "node:test";

import { checkLayout } from "./check-layout.mjs";
import { buildCLI, startServer } from "./test-server.mjs";

test("HTTP requests use the grid CLI contract", { timeout: 60_000 }, async t => {
  const { dir, cli } = await buildCLI(t);
  const binary = path.join(dir, "grid");
  const fixture = path.join(dir, "fixture.json");
  const pidFile = path.join(dir, "solver.pid");
  const input = { layoutType: "dag", rowCount: 14, nodes: [{ id: "a", label: "long label" }, { id: "b" }],
    edges: [], fixedPositions: { a: [0, 5], b: [2, 5] } };
  await writeFile(fixture, JSON.stringify(input));
  // Delegate normal requests to the real CLI. Reserve row overrides for controlled failures.
  await writeFile(binary, `#!/bin/sh
if [ "$*" = "layout --rows 2" ]; then
  echo $$ > "$PID_FILE"
  exec sleep 30
fi
case "$*" in
  "layout --rows 101") echo '{"code":"deadline_exceeded","message":"timeout"}' >&2; exit 1 ;;
  "layout --rows 102") echo '{"code":"layout_not_found","message":"no layout"}' >&2; exit 1 ;;
  "layout --rows 103") exit 1 ;;
  "layout --rows 104") echo '{"code":"resource_limit_exceeded","message":"limit"}' >&2; exit 1 ;;
esac
exec "$CLI" "$@"
`, { mode: 0o755 });
  const base = await startServer(t, [binary, fixture], { PID_FILE: pidFile, CLI: cli });
  const url = new URL("layout.json", base);

  await t.test("static assets and private paths", async () => {
    const page = await fetch(base);
    const html = await page.text();
    assert.ok(html.includes('src="./app.mjs"'));
    assert.doesNotMatch(html, /data-restore-file/);
    for (const asset of ["app.css", "renderer.css", "app.mjs", "draw.mjs", "renderer.mjs", "metrics.mjs"]) {
      const response = await fetch(new URL(asset, base));
      assert.equal(response.status, 200, asset);
      assert.match(response.headers.get("content-type"), asset.endsWith(".css") ? /text\/css/ : /text\/javascript/);
      assert.ok((await response.text()).length);
    }
    assert.equal((await fetch(new URL("server/grid.mjs", base))).status, 404);
  });

  await t.test("fixture and upload", async () => {
    for (const options of [{}, { method: "POST", body: JSON.stringify(input) }]) {
      const response = await fetch(url, options);
      assert.equal(response.status, 200);
      const { layout } = await response.json();
      assert.equal(layout.rows, 14);
      assert.equal(layout.columns, 3);
      assert.deepEqual(layout.nodes.map(n => [n.id, n.column, n.row, n.width]), [["a", 0, 5, 1], ["b", 2, 5, 1]]);
      assert.equal(layout.nodes[0].label, "long label");
    }
  });

  for (const type of ["tree", "dag", "directed-cycle", "undirected"]) {
    await t.test(type, async () => {
      const source = await readFile(new URL(`../../../examples/${type}.json`, import.meta.url));
      const result = JSON.parse(execFileSync(cli, ["layout"], { input: source }));
      const response = await fetch(new URL(`?example=${type}`, url));
      assert.equal(response.status, 200);
      checkLayout((await response.json()).layout, result, JSON.parse(source));
    });
  }

  await t.test("concurrent overrides are isolated", async () => {
    await Promise.all([9, 12, 15].map(async rows => {
      const response = await fetch(new URL("?rowCount=" + rows, url));
      assert.equal((await response.json()).layout.targetRowCount, rows);
    }));
  });

  for (const [query, status, code] of [
    ["rowCount=0", 400, "invalid_row_count"],
    ["example=missing", 404, "invalid_example"],
    ["rowCount=101", 504, "deadline_exceeded"],
    ["rowCount=102", 422, "layout_not_found"],
    ["rowCount=103", 500, "internal_error"],
    ["rowCount=104", 422, "resource_limit_exceeded"],
  ]) {
    await t.test(code, async () => {
      const response = await fetch(new URL("?" + query, url));
      assert.equal(response.status, status);
      assert.equal((await response.json()).error.code, code);
      assert.equal((await fetch(url)).status, 200);
    });
  }

  await t.test("oversized upload", async () => {
    const response = await fetch(url, { method: "POST", body: Buffer.alloc(16 * 1024 * 1024 + 1) });
    assert.equal(response.status, 413);
    assert.equal((await response.json()).error.code, "input_limit_exceeded");
  });

  await t.test("raw JSON survives row override", async () => {
    for (const body of [
      '{"layoutType":"tree","rowCount":1,"rowCount":2,"nodes":[{"id":"a"}],"edges":[]}',
      String.raw`{"nodes":[{"id":"a","\u0069d":"b"}]}`,
    ]) {
      const response = await fetch(new URL("?rowCount=3", url), { method: "POST", body });
      assert.equal(response.status, 422);
      const { error } = await response.json();
      assert.equal(error.code, "invalid_input");
      assert.match(error.message, /duplicate field/);
    }
    const fractional = JSON.stringify({ ...input, rowCount: 14 }).replace('"rowCount":14', '"rowCount":14.0');
    const rejected = await fetch(url, { method: "POST", body: fractional });
    assert.equal(rejected.status, 422);
    assert.equal((await rejected.json()).error.code, "invalid_input");
  });

  await t.test("invalid inputs and methods", async t => {
    const invalid = JSON.stringify({ ...input, nodes: [{ id: "a", width: "3" }] });
    await writeFile(fixture, invalid);
    t.after(() => writeFile(fixture, JSON.stringify(input)));
    for (const options of [{}, { method: "POST", body: invalid }]) {
      const response = await fetch(url, options);
      assert.equal(response.status, 422);
      assert.match((await response.json()).error.message, /width/);
    }
    assert.equal((await fetch(url, { method: "DELETE" })).status, 405);
    assert.equal((await fetch(url, { method: "POST", body: "{" })).status, 400);
  });

  await t.test("disconnect stops solver", async () => {
    const controller = new AbortController();
    url.searchParams.set("rowCount", "2");
    const request = fetch(url, { signal: controller.signal }).catch(error => error);
    let pid;
    for (let i = 0; !pid && i < 100; i++) {
      await delay(20);
      pid = Number(await readFile(pidFile, "utf8").catch(() => ""));
    }
    controller.abort();
    assert.equal((await request).name, "AbortError");
    assert.ok(pid);
    for (let i = 0; i < 100; i++) {
      try { process.kill(pid, 0); } catch (error) {
        assert.equal(error.code, "ESRCH");
        return;
      }
      await delay(20);
    }
    process.kill(pid, "SIGKILL");
    assert.fail("Disconnected request left grid running");
  });
});
