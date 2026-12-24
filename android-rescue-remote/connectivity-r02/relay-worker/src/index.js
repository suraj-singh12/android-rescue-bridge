// Android Rescue Remote R0.2 — bounded, opaque rendezvous relay.
//
// One Durable Object ("room") per pairing route. A room pairs exactly one
// phone socket with one desktop socket per channel kind:
//   sig  — small JSON text messages (WebRTC offer/answer exchange)
//   data — opaque binary frames carrying the endpoints' own TLS 1.3 stream
//
// The relay never sees keys or plaintext: endpoints run mutually pinned
// TLS 1.3 inside the data channel. The relay only enforces bounds
// (message size, bytes per room, room lifetime, sockets per role) and
// forwards frames. Nothing is written to storage except two small counters.
//
// Uses the WebSocket Hibernation API so idle rooms accrue no duration.

import { DurableObject } from "cloudflare:workers";

const ROUTE_RE = /^\/v1\/(sig|data)\/([A-Za-z0-9_-]{22,64})$/;
const ROLES = new Set(["phone", "desktop"]);
const SIG_BUDGET = 1024 * 1024; // bytes of signaling per room lifetime (in memory)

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

export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/healthz") {
      if (env.TEST_MODE === "1") {
        return Response.json({ ok: true, MAX_ROOM_BYTES: env.MAX_ROOM_BYTES, MAX_ROOM_SECONDS: env.MAX_ROOM_SECONDS, MAX_MESSAGE_BYTES: env.MAX_MESSAGE_BYTES });
      }
      return new Response("ok\n");
    }

    if (env.TEST_MODE === "1" && url.pathname === "/test/quota") {
      // Test-only control endpoint that emulates the documented Free-plan
      // daily-limit behaviour ("Error 1027" for Workers; "operations may fail"
      // for Durable Objects). Absent unless TEST_MODE=1.
      const q = env.QUOTA.get(env.QUOTA.idFromName("global"));
      const state = url.searchParams.get("state") ?? "";
      return Response.json(await q.set(state === "exhausted"));
    }

    const m = url.pathname.match(ROUTE_RE);
    if (!m) return new Response("not found\n", { status: 404 });
    if (req.headers.get("Upgrade")?.toLowerCase() !== "websocket") {
      return new Response("websocket upgrade required\n", { status: 426 });
    }
    const role = url.searchParams.get("role") ?? "";
    if (!ROLES.has(role)) return new Response("bad role\n", { status: 400 });

    if (env.TEST_MODE === "1") {
      const q = env.QUOTA.get(env.QUOTA.idFromName("global"));
      if ((await q.get()).exhausted) {
        // Mirrors the platform's Worker daily-limit response body.
        return new Response("error code: 1027\n", { status: 429 });
      }
    }

    const room = env.ROOMS.get(env.ROOMS.idFromName(m[2]));
    return room.fetch(req);
  },
};

export class RelayRoom extends DurableObject {
  constructor(ctx, env) {
    super(ctx, env);
    this.env = env;
    this.maxBytes = intVar(env, "MAX_ROOM_BYTES", 4 * 1024 ** 3);
    this.maxSeconds = intVar(env, "MAX_ROOM_SECONDS", 3600);
    this.maxMessage = intVar(env, "MAX_MESSAGE_BYTES", 1024 * 1024);
    this.bytes = 0;
    this.created = null;
    this.persistedAt = 0;
    this.msgCount = 0;
    // Load counters before any event is delivered. Message forwarding below
    // must never await: an await inside webSocketMessage lets the runtime
    // deliver the next message first, which reorders the byte stream.
    ctx.blockConcurrencyWhile(async () => {
      this.created = (await ctx.storage.get("created")) ?? null;
      this.bytes = (await ctx.storage.get("bytes")) ?? 0;
      this.persistedAt = this.bytes;
    });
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
  // with the socket carrying the same pair id. A reconnecting endpoint
  // therefore never lands in the middle of a stale end-to-end stream.
  dataPeer(att) {
    if (!att.pair) return undefined;
    return this.openSockets(`data:${this.other(att.role)}`).find((s) => this.att(s).pair === att.pair);
  }

  sigPeer(role) {
    return this.openSockets(`sig:${this.other(role)}`)[0];
  }

  retire(s, code, reason) {
    try {
      s.serializeAttachment({ ...this.att(s), replaced: true });
      s.close(code, reason);
    } catch {}
  }

  async fetch(req) {
    const url = new URL(req.url);
    const [, kind] = url.pathname.match(ROUTE_RE);
    const role = url.searchParams.get("role");

    if (this.created === null) {
      this.created = Date.now();
      await this.ctx.storage.put("created", this.created);
    }
    if (this.expired()) return new Response("room expired\n", { status: 410 });
    if (kind === "data" && this.bytes >= this.maxBytes) return new Response("room byte budget exhausted\n", { status: 429 });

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
    const att = { kind, role, pair: null };

    if (kind === "data") {
      const others = this.openSockets(`data:${this.other(role)}`);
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
    // Synchronous by design (see constructor).
    const att = this.att(ws);
    const { kind, role } = att;
    const size = typeof message === "string" ? message.length : message.byteLength;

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
      this.ctx.storage.put("bytes", this.bytes);
    }
    if (this.env.TEST_MODE === "1" && ++this.msgCount % 64 === 0) {
      const q = this.env.QUOTA.get(this.env.QUOTA.idFromName("global"));
      q.get().then((s) => { if (s.exhausted) this.closeAll(CLOSE.QUOTA, "quota exhausted (simulated)"); });
    }
  }

  async webSocketClose(ws, code, reason) {
    await this.finish(ws);
  }

  async webSocketError(ws) {
    await this.finish(ws);
  }

  async finish(ws) {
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
    if (this.ctx.getWebSockets().length === 0) {
      if (this.expired()) await this.ctx.storage.deleteAll();
      else if (this.bytes !== this.persistedAt) await this.ctx.storage.put("bytes", this.bytes);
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

// Test-only emulation of the account-wide daily quota.
export class QuotaSim extends DurableObject {
  async get() {
    return { exhausted: (await this.ctx.storage.get("exhausted")) === true };
  }
  async set(exhausted) {
    await this.ctx.storage.put("exhausted", exhausted);
    return { exhausted };
  }
}
