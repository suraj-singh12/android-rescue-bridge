// Android Rescue Remote R0.3 — bounded, opaque rendezvous relay (v0.3; R0.4 security fixes, version 0.4.0).
//
// One Durable Object ("room") per pairing route. A room pairs exactly one
// phone socket with one desktop socket per channel kind:
//   sig  — small JSON text messages (WebRTC offer/answer exchange)
//   data — opaque binary frames carrying the endpoints' own TLS 1.3 stream
//
// The relay never sees keys or plaintext: endpoints run mutually pinned
// TLS 1.3 inside the data channel. The relay only enforces bounds and
// forwards frames.
//
// v0.3 hardening (docs/RELAY.md):
//   - fail-closed deployment guard: RELAY_ENABLED must be "1"
//   - desktop admission tokens (HMAC-SHA256 over route and expiry)
//   - quota governor DO that refuses work before the Free-plan daily limits
//   - per-client-IP token-bucket rate limit on upgrades
//   - uniform JSON error contract (docs/RELAY_PROTOCOL.md)
//
// Uses the WebSocket Hibernation API so idle rooms accrue no duration.

import { DurableObject } from "cloudflare:workers";
import { verifyToken, relayKeyBytes } from "./token.js";
import { QuotaGovernor } from "./governor.js";

export { QuotaGovernor };

const VERSION = "0.4.0";
const ROUTE_RE = /^\/v1\/(sig|data)\/([A-Za-z0-9_-]{22,64})$/;
const ROLES = new Set(["phone", "desktop"]);
const SIG_BUDGET = 1024 * 1024; // bytes of signaling per room lifetime (in memory)
const ADMIT_HEADER = "x-arr-admit"; // set by the Worker only; stripped from client requests

// Close codes understood by the Go client (internal/transport/relay.go).
export const CLOSE = {
  PEER_LEFT: 4002,
  EXPIRED: 4004,
  BYTE_BUDGET: 4008,
  REPLACED: 4009,
  TOO_LARGE: 1009,
  QUOTA: 4029,
};

function intVar(env, name, dflt) {
  const v = Number.parseInt(env[name] ?? "", 10);
  return Number.isFinite(v) && v > 0 ? v : dflt;
}

function jsonError(status, error, { retryAfter, detail, headers = {} } = {}) {
  const body = { error };
  const h = { "cache-control": "no-store", ...headers };
  if (retryAfter !== undefined) {
    body.retry_after_s = retryAfter;
    h["retry-after"] = String(retryAfter);
  }
  if (detail !== undefined) body.detail = detail;
  return Response.json(body, { status, headers: h });
}

// ---- isolate-local caches that avoid spending DO requests on refusals ----
// Bounded; contents are keyed hashes and deadlines only.
const denyCache = new Map(); // ipKey -> untilMs (rate_limited)
let quotaDeniedUntil = 0; // quota_exhausted, until the governor's reset
const DENY_CACHE_MAX = 4096;

function cacheDeny(key, untilMs) {
  if (denyCache.size >= DENY_CACHE_MAX) denyCache.delete(denyCache.keys().next().value);
  denyCache.set(key, untilMs);
}

function clearCaches() {
  denyCache.clear();
  quotaDeniedUntil = 0;
}

const enc = new TextEncoder();
const hex = (buf) => [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, "0")).join("");
let ipKeyCache = { raw: undefined, key: null };

// Keyed hash of the client IP so neither the governor nor logs ever hold it.
async function clientKey(req, env) {
  let ip = req.headers.get("cf-connecting-ip") ?? "";
  if (env.TEST_MODE === "1") ip = req.headers.get("x-test-client-ip") ?? ip;
  if (!ip) ip = "unknown";
  const keyBytes = relayKeyBytes(env);
  if (!keyBytes) return hex(await crypto.subtle.digest("SHA-256", enc.encode("arr-rl-v1|" + ip))).slice(0, 32);
  if (ipKeyCache.raw !== env.RELAY_KEY) {
    ipKeyCache = {
      raw: env.RELAY_KEY,
      key: crypto.subtle.importKey("raw", keyBytes, { name: "HMAC", hash: "SHA-256" }, false, ["sign"]),
    };
  }
  const mac = await crypto.subtle.sign("HMAC", await ipKeyCache.key, enc.encode("arr-rl-v1|" + ip));
  return hex(mac).slice(0, 32);
}

function governor(env) {
  return env.GOVERNOR.get(env.GOVERNOR.idFromName("global"));
}

async function testEndpoint(url, env) {
  const g = governor(env);
  switch (url.pathname) {
    case "/test/quota": {
      // Emulates the platform's own Free-plan exhaustion ("Error 1027" for
      // Workers; "operations may fail" for Durable Objects).
      const q = env.QUOTA.get(env.QUOTA.idFromName("global"));
      return Response.json(await q.set((url.searchParams.get("state") ?? "") === "exhausted"));
    }
    case "/test/clock":
      clearCaches();
      return Response.json(await g.testClock(url.searchParams.get("offset_s") ?? "0"));
    case "/test/fault":
      clearCaches();
      return Response.json(await g.testFault(url.searchParams.get("governor") ?? "off"));
    case "/test/state":
      return Response.json(await g.testState());
  }
  return null;
}

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    const enabled = env.RELAY_ENABLED === "1";
    const test = env.TEST_MODE === "1";

    if (url.pathname === "/healthz") {
      const body = { ok: true, version: VERSION, enabled };
      if (test) {
        Object.assign(body, {
          test_mode: true,
          token_required: !!relayKeyBytes(env) || env.ALLOW_NO_TOKEN !== "1",
          MAX_ROOM_BYTES: env.MAX_ROOM_BYTES, MAX_ROOM_SECONDS: env.MAX_ROOM_SECONDS, MAX_MESSAGE_BYTES: env.MAX_MESSAGE_BYTES,
        });
      }
      return Response.json(body, { headers: { "cache-control": "no-store" } });
    }

    // Fail-closed deployment guard: nothing but /healthz unless explicitly enabled.
    if (!enabled) return jsonError(503, "relay_disabled");

    if (test && url.pathname.startsWith("/test/")) {
      const r = await testEndpoint(url, env);
      if (r) return r;
    }

    const m = url.pathname.match(ROUTE_RE);
    if (!m) return jsonError(404, "bad_request", { detail: "not_found" });
    if (req.headers.get("Upgrade")?.toLowerCase() !== "websocket") {
      return jsonError(426, "bad_request", { detail: "websocket_upgrade_required", headers: { upgrade: "websocket" } });
    }
    const role = url.searchParams.get("role") ?? "";
    if (!ROLES.has(role)) return jsonError(400, "bad_request", { detail: "bad_role" });
    const route = m[2];

    // Admission token (desktop role only).
    let auth = false;
    if (role === "desktop") {
      if (relayKeyBytes(env)) {
        const v = await verifyToken(env, route, url.searchParams.get("tok"), Math.floor(Date.now() / 1000));
        if (!v.ok) return jsonError(403, "bad_token", test ? { detail: v.reason } : {});
        auth = true;
      } else if (test && env.ALLOW_NO_TOKEN === "1") {
        auth = true; // explicit local-test bypass
      } else {
        return jsonError(503, "relay_misconfigured", { detail: test ? "RELAY_KEY missing or shorter than 32 bytes" : undefined });
      }
    }

    if (test) {
      const q = env.QUOTA.get(env.QUOTA.idFromName("global"));
      if ((await q.get()).exhausted) {
        // Mirrors the platform's Worker daily-limit response body (not JSON).
        return new Response("error code: 1027\n", { status: 429 });
      }
    }

    // Quota governor + per-IP rate limit. Any failure refuses (fail closed).
    const now = Date.now();
    if (quotaDeniedUntil > now) {
      return jsonError(503, "quota_exhausted", { retryAfter: Math.max(1, Math.ceil((quotaDeniedUntil - now) / 1000)) });
    }
    let ipKey;
    try {
      ipKey = await clientKey(req, env);
    } catch {
      return jsonError(503, "quota_unavailable", { retryAfter: 60 });
    }
    const until = denyCache.get(ipKey);
    if (until !== undefined) {
      if (until > now) return jsonError(429, "rate_limited", { retryAfter: Math.max(1, Math.ceil((until - now) / 1000)) });
      denyCache.delete(ipKey);
    }
    let verdict;
    try {
      verdict = await governor(env).admit(ipKey);
    } catch {
      return jsonError(503, "quota_unavailable", { retryAfter: 60 });
    }
    if (!verdict || verdict.ok !== true) {
      const ra = Number.isFinite(verdict?.retry_after_s) ? verdict.retry_after_s : 60;
      if (verdict?.error === "rate_limited") {
        cacheDeny(ipKey, now + ra * 1000);
        return jsonError(429, "rate_limited", { retryAfter: ra });
      }
      if (verdict?.error === "quota_exhausted") {
        quotaDeniedUntil = now + ra * 1000;
        return jsonError(503, "quota_exhausted", { retryAfter: ra, detail: test ? verdict.reason : undefined });
      }
      return jsonError(503, "quota_unavailable", { retryAfter: 60 });
    }

    // Forward to the room. The admission header is always overwritten here,
    // and the token is dropped from the URL the room sees.
    const fwdUrl = new URL(url);
    fwdUrl.searchParams.delete("tok");
    const h = new Headers(req.headers);
    h.set(ADMIT_HEADER, JSON.stringify({ auth, day: verdict.day }));
    const room = env.ROOMS.get(env.ROOMS.idFromName(route));
    return room.fetch(new Request(fwdUrl.toString(), { method: req.method, headers: h }));
  },
};

export class RelayRoom extends DurableObject {
  constructor(ctx, env) {
    super(ctx, env);
    this.env = env;
    this.maxBytes = intVar(env, "MAX_ROOM_BYTES", 4 * 1024 ** 3);
    this.maxSeconds = intVar(env, "MAX_ROOM_SECONDS", 3600);
    this.maxMessage = intVar(env, "MAX_MESSAGE_BYTES", 1024 * 1024);
    // Usage batches start small and double up to REPORT_EVERY_MSGS /
    // REPORT_EVERY_BYTES, so a signaling-only room that hibernates loses at
    // most a small prepaid batch while bulk transfers report rarely.
    this.maxBatchMsgs = intVar(env, "REPORT_EVERY_MSGS", 1000);
    this.maxBatchBytes = intVar(env, "REPORT_EVERY_BYTES", 64 * 1024 * 1024);
    this.nextBatchMsgs = Math.min(intVar(env, "REPORT_FIRST_MSGS", 16), this.maxBatchMsgs);
    this.msgCount = 0;
    // Usage prepaid to the governor vs. actually used (in memory). Prepaying
    // a batch before it is used means hibernation/eviction can only make the
    // governor over-count, never under-count.
    this.used = { msgs: 0, bytes: 0 };
    this.paid = { msgs: 0, bytes: 0 };
    this.pendingRows = 0;
    this.govDay = null;
    // Synchronous KV (SQLite-backed). Message forwarding below must never
    // await: an await inside webSocketMessage lets the runtime deliver the
    // next message first, which reorders the byte stream.
    const kv = ctx.storage.kv;
    this.created = kv.get("created") ?? null;
    this.stored = this.created !== null;
    this.bytes = kv.get("bytes") ?? 0;
    this.persistedAt = this.bytes;
    if (this.created === null) {
      // Rooms without a desktop keep their creation time in socket
      // attachments only, so strangers cannot cause SQLite writes.
      for (const s of ctx.getWebSockets()) {
        const c = this.att(s).created;
        if (c && (this.created === null || c < this.created)) this.created = c;
      }
    }
    // Keepalive that never wakes the object.
    ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong"));
  }

  expired(now = Date.now()) {
    return this.created !== null && now - this.created > this.maxSeconds * 1000;
  }

  att(s) {
    try { return s.deserializeAttachment() ?? {}; } catch { return {}; }
  }

  openSockets(tag) {
    return this.ctx.getWebSockets(tag).filter((s) => s.readyState === WebSocket.OPEN && !this.att(s).replaced);
  }

  other(role) { return role === "phone" ? "desktop" : "phone"; }

  // Data sockets are single-use: each is paired at most once, and only
  // with the socket carrying the same pair id.
  dataPeer(att) {
    if (!att.pair) return undefined;
    return this.openSockets(`data:${this.other(att.role)}`).find((s) => this.att(s).pair === att.pair);
  }

  // Signaling peer. Only token-admitted desktops count as peers.
  sigPeer(role) {
    return this.openSockets(`sig:${this.other(role)}`).find((s) => role === "desktop" || this.att(s).auth === true);
  }

  retire(s, code, reason) {
    try {
      s.serializeAttachment({ ...this.att(s), replaced: true });
      s.close(code, reason);
    } catch {}
  }

  put(key, value) {
    this.ctx.storage.kv.put(key, value);
    this.pendingRows += 1;
  }

  async fetch(req) {
    const url = new URL(req.url);
    const [, kind] = url.pathname.match(ROUTE_RE);
    const role = url.searchParams.get("role");
    let admit = {};
    try { admit = JSON.parse(req.headers.get(ADMIT_HEADER) ?? "{}"); } catch {}
    if (admit.day) this.govDay = admit.day;
    // Defense in depth: the Worker only forwards token-verified desktops.
    if (role === "desktop" && admit.auth !== true) return jsonError(403, "bad_token");

    const now = Date.now();
    if (this.created === null) this.created = now;
    if (role === "desktop" && !this.stored) {
      // First SQLite row is written only once a token-holding desktop joined.
      this.put("created", this.created);
      this.stored = true;
    }
    if (this.expired(now)) return jsonError(410, "room_expired");
    if (kind === "data" && this.bytes >= this.maxBytes) return jsonError(429, "room_budget");

    // One live socket per role and kind: a reconnecting endpoint replaces
    // its stale socket (for example after a network change).
    for (const old of this.openSockets(`${kind}:${role}`)) {
      const partner = kind === "data" ? this.dataPeer(this.att(old)) : undefined;
      this.retire(old, CLOSE.REPLACED, "replaced");
      if (partner) this.retire(partner, CLOSE.PEER_LEFT, "peer reconnected");
    }

    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);
    this.ctx.acceptWebSocket(server, [`${kind}:${role}`, kind]);
    const att = { kind, role, pair: null, auth: admit.auth === true, created: this.created };

    if (kind === "data") {
      // Pairing needs one phone and one token-admitted desktop.
      const others = this.openSockets(`data:${this.other(role)}`).filter((s) => role === "desktop" || this.att(s).auth === true);
      const free = others.find((s) => !this.att(s).pair);
      for (const s of others) if (s !== free) this.retire(s, CLOSE.PEER_LEFT, "stale"); // already used
      if (free) {
        const id = crypto.randomUUID();
        att.pair = id;
        free.serializeAttachment({ ...this.att(free), pair: id });
        server.serializeAttachment(att);
        const msg = JSON.stringify({ t: "paired" });
        server.send(msg);
        try { free.send(msg); } catch {}
      } else {
        server.serializeAttachment(att);
        server.send(JSON.stringify({ t: "waiting" }));
      }
    } else {
      server.serializeAttachment(att);
      const peer = this.sigPeer(role);
      const msg = JSON.stringify({ t: peer ? "paired" : "waiting" });
      server.send(msg);
      if (peer) try { peer.send(JSON.stringify({ t: "paired" })); } catch {}
    }
    return new Response(null, { status: 101, webSocket: client });
  }

  webSocketMessage(ws, message) {
    // Synchronous by design (see constructor): forward first, then account.
    const size = typeof message === "string" ? message.length : message.byteLength;
    this.forward(ws, message, size);
    this.account(size);
  }

  forward(ws, message, size) {
    const att = this.att(ws);
    const { kind, role } = att;

    if (size > this.maxMessage) { ws.close(CLOSE.TOO_LARGE, "message too large"); return; }
    if (this.expired()) { this.closeAll(CLOSE.EXPIRED, "room expired"); return; }

    if (kind === "sig") {
      // Signaling has its own small budget so a direct path can still be
      // negotiated after the data budget is spent.
      this.sigBytes = (this.sigBytes ?? 0) + size;
      if (this.sigBytes > SIG_BUDGET) { ws.close(CLOSE.BYTE_BUDGET, "signaling budget"); return; }
    } else {
      this.bytes += size;
      if (this.bytes > this.maxBytes) { this.closeKind("data", CLOSE.BYTE_BUDGET, "byte budget"); return; }
    }

    const peer = kind === "data" ? this.dataPeer(att) : this.sigPeer(role);
    if (!peer) {
      if (kind === "data") ws.close(CLOSE.PEER_LEFT, "no peer");
      return;
    }
    try { peer.send(message); } catch { ws.close(CLOSE.PEER_LEFT, "peer send failed"); return; }

    if (this.bytes - this.persistedAt >= 64 * 1024 * 1024) {
      // Bounded write rate: one row per 64 MiB keeps Free-plan writes tiny.
      this.persistedAt = this.bytes;
      this.put("bytes", this.bytes);
    }
    if (this.env.TEST_MODE === "1" && ++this.msgCount % 64 === 0) {
      const q = this.env.QUOTA.get(this.env.QUOTA.idFromName("global"));
      q.get().then((s) => { if (s.exhausted) this.closeAll(CLOSE.QUOTA, "quota exhausted (simulated)"); });
    }
  }

  // Counts every incoming message (also dropped ones: the platform bills
  // them). Charges the governor one batch ahead; never awaits.
  account(size) {
    const u = this.used, p = this.paid;
    u.msgs += 1;
    u.bytes += size;
    if (u.msgs <= p.msgs && u.bytes <= p.bytes) return;
    const bm = this.nextBatchMsgs;
    const bb = Math.min(this.maxBatchBytes, bm * 65536);
    this.nextBatchMsgs = Math.min(bm * 2, this.maxBatchMsgs);
    const delta = {
      msgs: u.msgs + bm - p.msgs,
      bytes: Math.max(0, u.bytes + bb - p.bytes),
      rows: this.pendingRows,
      day: this.govDay,
    };
    p.msgs = u.msgs + bm;
    p.bytes = Math.max(p.bytes, u.bytes + bb);
    this.pendingRows = 0;
    this.report(delta, true);
  }

  report(delta, enforce) {
    const onFail = () => { if (enforce) this.closeKind("data", CLOSE.QUOTA, "quota exhausted"); };
    let p;
    try {
      p = governor(this.env).report(delta);
    } catch {
      onFail();
      return;
    }
    p.then((r) => {
      if (r?.day) this.govDay = r.day;
      if (!r || r.ok !== true) onFail();
    }, onFail);
  }

  async webSocketClose(ws, code, reason) {
    this.finish(ws);
  }

  async webSocketError(ws) {
    this.finish(ws);
  }

  finish(ws) {
    const att = this.att(ws);
    if (!att.kind) return;
    try { ws.close(1000, "closed"); } catch {}
    if (att.kind === "data") {
      const peer = this.dataPeer(att);
      if (peer) this.retire(peer, CLOSE.PEER_LEFT, "peer left");
    } else if (!att.replaced) {
      const peer = this.sigPeer(att.role);
      if (peer) try { peer.send(JSON.stringify({ t: "peer_left" })); } catch {}
    }
    const open = this.ctx.getWebSockets().filter((s) => s !== ws && s.readyState === WebSocket.OPEN);
    if (open.length === 0) {
      if (this.stored) {
        if (this.expired()) {
          this.ctx.storage.kv.delete("created");
          this.ctx.storage.kv.delete("bytes");
          this.pendingRows += 2;
          this.stored = false;
        } else if (this.bytes !== this.persistedAt) {
          this.persistedAt = this.bytes;
          this.put("bytes", this.bytes);
        }
      }
      // Room-close report: refund the unused prepaid batch, add row writes.
      const delta = {
        msgs: -(this.paid.msgs - this.used.msgs),
        bytes: -(this.paid.bytes - this.used.bytes),
        rows: this.pendingRows,
        day: this.govDay,
      };
      this.paid = { ...this.used };
      this.pendingRows = 0;
      if (delta.msgs || delta.bytes || delta.rows) this.report(delta, false);
    }
  }

  closeKind(kind, code, reason) {
    for (const s of this.ctx.getWebSockets(kind)) {
      try { s.close(code, reason); } catch {}
    }
  }

  closeAll(code, reason) {
    for (const s of this.ctx.getWebSockets()) {
      try { s.close(code, reason); } catch {}
    }
  }
}

// Test-only emulation of the platform's account-wide daily quota.
export class QuotaSim extends DurableObject {
  async get() {
    return { exhausted: (await this.ctx.storage.get("exhausted")) === true };
  }
  async set(exhausted) {
    await this.ctx.storage.put("exhausted", exhausted);
    return { exhausted };
  }
}
