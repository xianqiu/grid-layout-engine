import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { drawingLayout } from "./layout-adapter.mjs";
import { PreviewError } from "./error.mjs";

const run = promisify(execFile);

export async function solve(binary, source, rows, signal) {
  const args = ["layout"];
  if (rows !== null) args.push("--rows", String(Number(rows)));
  const child = run(binary, args, {
    signal, timeout: 20_000, killSignal: "SIGKILL", maxBuffer: 64 * 1024 * 1024,
  });
  // An early CLI exit is reported by execFile even if stdin is still draining.
  child.child.stdin.on("error", () => {});
  child.child.stdin.end(source);
  let stdout;
  try {
    ({ stdout } = await child);
  } catch (error) {
    if (error.killed) throw new PreviewError(504, "deadline_exceeded", "Layout timed out");
    let diagnostic;
    try { diagnostic = JSON.parse(error.stderr); } catch {}
    if (typeof diagnostic?.code === "string" && typeof diagnostic.message === "string") {
      if (diagnostic.code === "invalid_input") {
        // Preserve the HTTP distinction between malformed JSON and invalid layouts.
        try { JSON.parse(source); } catch (error) {
          throw new PreviewError(400, "invalid_json", error.message);
        }
      }
      const statuses = { invalid_input: 422, input_limit_exceeded: 413, layout_not_found: 422,
        resource_limit_exceeded: 422, deadline_exceeded: 504 };
      throw new PreviewError(statuses[diagnostic.code] ?? 500, diagnostic.code, diagnostic.message);
    }
    throw new Error("Unable to run grid layout", { cause: error });
  }
  return drawingLayout(JSON.parse(stdout), JSON.parse(source).nodes);
}
