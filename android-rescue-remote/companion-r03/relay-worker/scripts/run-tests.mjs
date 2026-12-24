#!/usr/bin/env node
// `npm test`: runs the deploy guard, then every node:test suite (each suite
// spawns and stops its own local workerd relays). Writes
//   evidence/results.jsonl     one JSON line per test (suite, name, ok, details)
//   evidence/test-console.log  full console output
//   evidence/environment.json  tool versions and run time
import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, rmSync, readFileSync, readdirSync, writeFileSync, createWriteStream } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..");
const EV = join(ROOT, "evidence");
mkdirSync(EV, { recursive: true });
rmSync(join(EV, "results.jsonl"), { force: true });

const log = createWriteStream(join(EV, "test-console.log"));
const out = (s) => { process.stdout.write(s); log.write(s); };

const ver = (p) => { try { return JSON.parse(readFileSync(join(ROOT, "node_modules", p, "package.json"), "utf8")).version; } catch { return null; } };
const env = {
  started_at: new Date().toISOString(), node: process.version, wrangler: ver("wrangler"), miniflare: ver("miniflare"),
  workerd: ver("workerd"), platform: `${process.platform}-${process.arch}`, note: "local workerd only (wrangler dev --local); no Cloudflare account, no deployment",
};
writeFileSync(join(EV, "environment.json"), JSON.stringify(env, null, 2) + "\n");
out(`# environment ${JSON.stringify(env)}\n`);

const guard = spawnSync(process.execPath, [join(ROOT, "scripts", "check-deploy-disabled.mjs")], { encoding: "utf8" });
out(`# check-deploy-disabled: exit ${guard.status}\n${guard.stdout}${guard.stderr}`);
if (guard.status !== 0) { log.end(); process.exit(1); }

const files = readdirSync(join(ROOT, "test")).filter((f) => f.endsWith(".test.mjs")).sort().map((f) => join("test", f));
const child = spawn(process.execPath, ["--test", "--test-concurrency=4", "--test-reporter=spec", ...files], {
  cwd: ROOT, env: { ...process.env, NO_COLOR: "1", FORCE_COLOR: "0" }, stdio: ["ignore", "pipe", "pipe"],
});
child.stdout.on("data", (b) => out(b.toString()));
child.stderr.on("data", (b) => out(b.toString()));
child.on("close", (code) => {
  let lines = [];
  try { lines = readFileSync(join(EV, "results.jsonl"), "utf8").trim().split("\n").map((l) => JSON.parse(l)); } catch {}
  const pass = lines.filter((l) => l.ok).length;
  out(`# results.jsonl: ${lines.length} tests, ${pass} passed, ${lines.length - pass} failed; node --test exit ${code}\n`);
  log.end(() => process.exit(code ?? 1));
});
