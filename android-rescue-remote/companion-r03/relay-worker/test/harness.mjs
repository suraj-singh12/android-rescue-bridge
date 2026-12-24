// Test harness: spawns a local workerd relay (`wrangler dev --local`) per
// suite, plus small HTTP/WebSocket helpers. No Cloudflare account is used.
// Synthetic data only.

import { spawn } from "node:child_process";
import { appendFileSync, mkdirSync, mkdtempSync, rmSync } from "node:fs";
import { createServer } from "node:net";
import { request } from "node:http";
import { tmpdir } from "node:os";
import { join, dirname, basename } from "node:path";
import { fileURLToPath } from "node:url";
import { randomBytes } from "node:crypto";
import { test } from "node:test";

export const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..");
export const EVIDENCE = join(ROOT, "evidence");
export const RESULTS = join(EVIDENCE, "results.jsonl");

export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
export const route = () => randomBytes(16).toString("base64url"); // 22 chars, like a real 128-bit route

function freePort() {
  return new Promise((res, rej) => {
    const s = createServer();
    s.unref();
    s.on("error", rej);
    s.listen(0, "127.0.0.1", () => { const { port } = s.address(); s.close(() => res(port)); });
  });
}

export async function startRelay(vars, label, { persistDir } = {}) {
  const port = await freePort();
  const persist = persistDir ?? mkdtempSync(join(tmpdir(), `arr-r03-${label}-`));
  const home = join(ROOT, ".wrangler-home");
  mkdirSync(home, { recursive: true });
  const args = ["dev", "--local", "--port", String(port), "--ip", "127.0.0.1", "--inspector-port", "0",
    "--persist-to", persist, "--name", persistDir ? `arr-relay-r03-${label}` : `arr-relay-r03-${label}-${port}`, "--log-level", "warn"];
  for (const [k, v] of Object.entries(vars)) args.push("--var", `${k}:${v}`);
  const child = spawn(join(ROOT, "node_modules", ".bin", "wrangler"), args, {
    cwd: ROOT,
    detached: true, // own process group, so stop() also kills workerd
    stdio: ["ignore", "pipe", "pipe"],
    env: { ...process.env, WRANGLER_SEND_METRICS: "false", DO_NOT_TRACK: "1", CI: "1", XDG_CONFIG_HOME: home,
      WRANGLER_LOG_PATH: join(home, "logs"), NO_COLOR: "1", FORCE_COLOR: "0",
      CLOUDFLARE_CF_FETCH_ENABLED: "false" }, // no request to workers.cloudflare.com/cf.json
  });
  const log = [];
  const cap = (b) => { for (const l of b.toString().split("\n")) if (l && log.length < 5000) log.push(l); };
  child.stdout.on("data", cap);
  child.stderr.on("data", cap);
  const http = `http://127.0.0.1:${port}`;
  const relay = {
    port, http, ws: `ws://127.0.0.1:${port}`, log, vars, persist,
    stop() {
      try { process.kill(-child.pid, "SIGKILL"); } catch {}
      if (!persistDir) try { rmSync(persist, { recursive: true, force: true }); } catch {}
    },
  };
  const deadline = Date.now() + 90_000;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) break;
    try {
      const r = await fetch(`${http}/healthz`);
      if (r.status === 200) { await r.arrayBuffer(); return relay; }
    } catch {}
    await sleep(250);
  }
  relay.stop();
  throw new Error(`relay did not start:\n${log.join("\n")}`);
}

// Raw HTTP upgrade attempt: returns { status, headers, body, json }.
export function upgrade(url, headers = {}) {
  return new Promise((res, rej) => {
    const req = request(url, {
      headers: { Connection: "Upgrade", Upgrade: "websocket", "Sec-WebSocket-Version": "13",
        "Sec-WebSocket-Key": randomBytes(16).toString("base64"), ...headers },
    });
    req.on("upgrade", (resp, socket) => { socket.destroy(); res({ status: resp.statusCode, headers: resp.headers, body: "", json: null }); });
    req.on("response", (resp) => {
      let body = "";
      resp.on("data", (c) => (body += c));
      resp.on("end", () => {
        let json = null;
        try { json = JSON.parse(body); } catch {}
        res({ status: resp.statusCode, headers: resp.headers, body, json });
      });
    });
    req.on("error", rej);
    req.end();
  });
}

// WebSocket client wrapper over Node's global WebSocket (undici).
export function openWS(url, headers = {}) {
  return new Promise((res, rej) => {
    const ws = new WebSocket(url, { headers });
    ws.binaryType = "arraybuffer";
    const queue = [], waiters = [];
    let closeInfo = null;
    const closeWaiters = [];
    ws.onmessage = (ev) => {
      const m = typeof ev.data === "string" ? ev.data : new Uint8Array(ev.data);
      if (w.onBinary && typeof m !== "string") { w.onBinary(m); return; }
      const wt = waiters.shift();
      if (wt) wt.resolve(m); else queue.push(m);
    };
    ws.onclose = (ev) => {
      closeInfo = { code: ev.code, reason: ev.reason };
      for (const c of closeWaiters.splice(0)) c(closeInfo);
      for (const wt of waiters.splice(0)) wt.reject(Object.assign(new Error(`closed ${ev.code} ${ev.reason}`), closeInfo));
    };
    const w = {
      ws,
      onBinary: null,
      send: (d) => ws.send(d),
      close: (c = 1000, r = "") => { try { ws.close(c, r); } catch {} },
      get closed() { return closeInfo; },
      get received() { return queue.length; },
      next(timeoutMs = 10_000) {
        if (queue.length) return Promise.resolve(queue.shift());
        if (closeInfo) return Promise.reject(Object.assign(new Error(`closed ${closeInfo.code}`), closeInfo));
        return new Promise((resolve, reject) => {
          const t = setTimeout(() => { const i = waiters.indexOf(e); if (i >= 0) waiters.splice(i, 1); reject(new Error("timeout waiting for message")); }, timeoutMs);
          const e = { resolve: (v) => { clearTimeout(t); resolve(v); }, reject: (x) => { clearTimeout(t); reject(x); } };
          waiters.push(e);
        });
      },
      async nextJSON(timeoutMs) { const m = await w.next(timeoutMs); return JSON.parse(m); },
      waitClose(timeoutMs = 15_000) {
        if (closeInfo) return Promise.resolve(closeInfo);
        return new Promise((resolve, reject) => {
          const t = setTimeout(() => reject(new Error("timeout waiting for close")), timeoutMs);
          closeWaiters.push((ci) => { clearTimeout(t); resolve(ci); });
        });
      },
    };
    ws.onopen = () => res(w);
    ws.onerror = () => { if (ws.readyState !== WebSocket.OPEN) rej(new Error(`websocket failed: ${url}`)); };
  });
}

export async function getJSON(url) {
  const r = await fetch(url);
  const text = await r.text();
  let json = null;
  try { json = JSON.parse(text); } catch {}
  return { status: r.status, headers: Object.fromEntries(r.headers), json, text };
}

// test() wrapper that also appends one JSONL line per test to evidence/results.jsonl.
export function rtest(suite, name, fn, opts = {}) {
  test(name, opts, async (t) => {
    const details = {};
    const t0 = Date.now();
    let error = null;
    try {
      await fn(details, t);
    } catch (e) {
      error = e;
    }
    mkdirSync(EVIDENCE, { recursive: true });
    appendFileSync(RESULTS, JSON.stringify({ suite, name, ok: !error, duration_ms: Date.now() - t0, details,
      ...(error ? { error: String(error?.stack ?? error).slice(0, 2000) } : {}) }) + "\n");
    if (error) throw error;
  });
}

export const suiteName = (metaUrl) => basename(fileURLToPath(metaUrl)).replace(/\.test\.mjs$/, "");
