import { spawn, execFileSync } from "node:child_process";
import { once } from "node:events";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { createInterface } from "node:readline";
import { fileURLToPath } from "node:url";

export async function buildCLI(t) {
  const dir = await mkdtemp(path.join(tmpdir(), "preview-test-"));
  const cli = path.join(dir, "cli");
  t.after(() => rm(dir, { recursive: true, force: true }));
  execFileSync("go", ["build", "-o", cli, "./cmd/grid"], { cwd: new URL("../../../", import.meta.url) });
  return { dir, cli };
}

export async function startServer(t, args, env = {}) {
  const server = spawn(process.execPath, [fileURLToPath(new URL("./serve.mjs", import.meta.url)), ...args],
    { env: { ...process.env, ...env, PORT: "0" }, stdio: ["ignore", "pipe", "pipe"] });
  const stopped = once(server, "exit");
  let stderr = "";
  server.stderr.on("data", chunk => { stderr = (stderr + chunk).slice(-4096); });
  t.after(async () => {
    server.kill();
    await stopped;
    if (!t.passed && stderr) t.diagnostic(stderr);
  });
  const lines = createInterface({ input: server.stdout });
  const [base] = await Promise.race([once(lines, "line"), stopped.then(() => { throw Error("Server exited: " + stderr); })]);
  return base;
}
