import { readFile } from "node:fs/promises";
import { createServer } from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { PreviewError } from "./error.mjs";
import { solve } from "./grid.mjs";

const root = fileURLToPath(new URL("../../../", import.meta.url));
const [binary, fixture] = process.argv.slice(2);
const examples = new Set(["tree", "dag", "directed-cycle", "undirected"]);
const files = new Map([
  ["/", ["../web/index.html", "text/html"]],
  ...["app", "renderer"].map(name => [`/${name}.css`, [`../web/${name}.css`, "text/css"]]),
  ...["app", "draw", "renderer", "metrics"].map(name => [`/${name}.mjs`, [`../web/${name}.mjs`, "text/javascript"]]),
]);

async function readUpload(request) {
  let size = 0;
  const chunks = [];
  for await (const chunk of request.iterator({ destroyOnReturn: false })) {
    size += chunk.length;
    if (size > 16 * 1024 * 1024) {
      request.resume();
      throw new PreviewError(413, "input_limit_exceeded", "Test input exceeds 16 MiB");
    }
    chunks.push(chunk);
  }
  return Buffer.concat(chunks);
}

function send(response, type, body, status = 200) {
  response.writeHead(status, { "Content-Type": `${type}; charset=utf-8`, "Cache-Control": "no-store" });
  response.end(body);
}

const server = createServer(async (request, response) => {
  const controller = new AbortController();
  response.once("close", () => {
    if (!response.writableEnded) controller.abort();
  });
  try {
    const url = new URL(request.url, "http://localhost");
    const layoutRequest = url.pathname === "/layout.json";
    const file = files.get(url.pathname);
    if (!layoutRequest && !file) return send(response, "text/plain", "Not found", 404);
    if (request.method !== "GET" && !(layoutRequest && request.method === "POST")) {
      response.setHeader("Allow", layoutRequest ? "GET, POST" : "GET");
      throw new PreviewError(405, "method_not_allowed", "Unsupported request method");
    }
    if (file) {
      let body = await readFile(new URL(file[0], import.meta.url), "utf8");
      if (url.pathname === "/") {
        const options = Array.from(examples, type =>
          `<option value="${type}">${type}</option>`);
        body = body.replace("<!-- examples -->", options.join(""));
        if (fixture) body = body.replace("data-restore-file", "");
      }
      return send(response, file[1], body);
    }
    const rows = url.searchParams.get("rowCount");
    if (rows !== null && (!Number.isSafeInteger(Number(rows)) || Number(rows) < 1)) {
      throw new PreviewError(400, "invalid_row_count", "Row count must be a positive integer");
    }
    const uploaded = request.method === "POST";
    const type = url.searchParams.get("example");
    if (type !== null && !examples.has(type)) throw new PreviewError(404, "invalid_example", "Unknown example");
    const inputPath = path.resolve(root, type === null && fixture ? fixture : `examples/${type ?? "tree"}.json`);
    const source = uploaded ? await readUpload(request) : await readFile(inputPath);
    const layout = await solve(binary, source, rows, controller.signal);
    const name = uploaded ? url.searchParams.get("file") ?? "input.json" : inputPath;
    send(response, "application/json", JSON.stringify({ file: path.basename(name), layout }));
  } catch (error) {
    if (response.destroyed) return;
    if (!(error instanceof PreviewError)) console.error(error);
    const { status, code, message } = error instanceof PreviewError ? error :
      new PreviewError(500, "internal_error", "Unable to load preview. See server diagnostics.");
    send(response, "application/json", JSON.stringify({ error: { code, message } }), status);
  }
});

server.listen(Number(process.env.PORT ?? 8018), "127.0.0.1", () => {
  console.log(`http://127.0.0.1:${server.address().port}/`);
});
server.on("error", error => {
  console.error(`启动预览失败：${error.message}`);
  process.exitCode = 1;
});
