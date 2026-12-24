// Builds the todo example, gives it a superuser and serves it for the
// tests. Playwright starts this (playwright.config.ts) and stops it.
// Everything it makes is in e2e/.run, which is not committed.
import { spawn, spawnSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { mkdirSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const run = path.join(here, ".run");
const repository = path.resolve(here, "../../..");
const program = path.join(run, process.platform === "win32" ? "todo.exe" : "todo");
const email = "e2e@example.com";

/** must runs a command to its end and stops everything if it fails. */
function must(command, args, options) {
  const done = spawnSync(command, args, { stdio: ["pipe", "inherit", "inherit"], ...options });
  if (done.status !== 0) {
    console.error(`${command} ${args.join(" ")} failed`);
    process.exit(1);
  }
}

rmSync(run, { recursive: true, force: true });
mkdirSync(run, { recursive: true });
must("go", ["build", "-o", program, "./examples/todo_simple"], { cwd: repository });

// A password nobody chose, for a database that lives as long as the run.
const password = randomBytes(18).toString("base64url");
must(program, ["createsuperuser", email], { cwd: run, input: password + "\n" });
writeFileSync(path.join(run, "login.json"), JSON.stringify({ email, password }), { mode: 0o600 });

const server = spawn(program, [], {
  cwd: run,
  env: { ...process.env, GORF_ADDR: process.env.E2E_ADDR ?? "127.0.0.1:8794", GIN_MODE: "release" },
  stdio: "inherit",
});
for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, () => server.kill(signal));
}
server.on("exit", (code) => process.exit(code ?? 0));
