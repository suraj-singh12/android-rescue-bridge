// Quota governor (relay v0.3): one Durable Object ("global") that keeps the
// relay below the Cloudflare Free-plan daily limits and rate-limits upgrades
// per client.
//
// Counters for the current UTC day (persisted as ONE SQLite row, written at
// most once per QUOTA_PERSIST_EVERY calls or QUOTA_PERSIST_MS):
//   requests  estimated Durable Object requests: every admit() and report()
//             call, every room fetch (WebSocket upgrade), and incoming
//             WebSocket messages / INCOMING_MSG_RATIO
//   upgrades  WebSocket upgrades admitted (each is one Worker request)
//   bytes     bytes received by rooms (relayed or dropped)
//   rows      SQLite rows written (rooms report theirs; the governor counts its own)
//
// Persistence: the state row is written immediately once QUOTA_PERSIST_EVERY
// calls or QUOTA_PERSIST_REQUESTS estimated requests are unsaved; smaller
// changes are flushed by an alarm QUOTA_FLUSH_MS later (one alarm per
// window), so an idle governor that gets evicted loses nothing in practice.
//
// Rate-limit buckets live in memory only (bounded Map keyed by a keyed hash
// of the client IP that the Worker computes; raw IPs never reach this object).

import { DurableObject } from "cloudflare:workers";

function num(env, name, dflt, { allowZero = false } = {}) {
  const v = Number(env[name]);
  if (!Number.isFinite(v) || (allowZero ? v < 0 : v <= 0)) return dflt;
  return v;
}

export function governorConfig(env) {
  return {
    requestBudget: num(env, "DAILY_REQUEST_BUDGET", 80000),
    upgradeBudget: num(env, "DAILY_UPGRADE_BUDGET", 80000),
    bytesBudget: num(env, "DAILY_BYTES_BUDGET", 0, { allowZero: true }), // 0 = not enforced
    rowsBudget: num(env, "DAILY_ROWS_BUDGET", 80000),
    msgRatio: num(env, "INCOMING_MSG_RATIO", 1),
    ratePerMin: num(env, "RATE_LIMIT_PER_MIN", 30),
    rateBurst: num(env, "RATE_LIMIT_BURST", 10),
    rateMaxKeys: num(env, "RATE_LIMIT_MAX_KEYS", 10000),
    persistEvery: num(env, "QUOTA_PERSIST_EVERY", 25),
    persistRequests: num(env, "QUOTA_PERSIST_REQUESTS", 100),
    flushMs: num(env, "QUOTA_FLUSH_MS", 30000),
  };
}

export function utcDay(ms) {
  return new Date(ms).toISOString().slice(0, 10);
}

export function secondsToUtcMidnight(ms) {
  const d = new Date(ms);
  const next = Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate() + 1);
  return Math.max(1, Math.ceil((next - ms) / 1000));
}

const fresh = (day) => ({ day, requests: 0, upgrades: 0, bytes: 0, rows: 0 });

export class QuotaGovernor extends DurableObject {
  constructor(ctx, env) {
    super(ctx, env);
    this.env = env;
    this.cfg = governorConfig(env);
    this.test = env.TEST_MODE === "1";
    const kv = ctx.storage.kv;
    this.st = kv.get("state") ?? fresh(null);
    this.offsetMs = this.test ? kv.get("clock_offset_ms") ?? 0 : 0;
    this.fault = this.test ? kv.get("fault") ?? null : null;
    this.unsaved = 0; // calls since the last write
    this.unsavedReq = 0; // estimated requests since the last write
    this.alarmPending = false;
    this.buckets = new Map(); // ipKey -> { tokens, ts }
  }

  now() {
    return Date.now() + this.offsetMs;
  }

  save(reqDelta, force = false) {
    this.unsaved += 1;
    this.unsavedReq += reqDelta;
    if (force || this.unsaved >= this.cfg.persistEvery || this.unsavedReq >= this.cfg.persistRequests) {
      this.flush();
    } else if (!this.alarmPending) {
      this.alarmPending = true;
      this.st.rows += 1; // setAlarm() is billed as one row written
      this.ctx.storage.setAlarm(Date.now() + this.cfg.flushMs);
    }
  }

  flush() {
    this.st.rows += 1; // this write
    this.ctx.storage.kv.put("state", this.st);
    this.unsaved = 0;
    this.unsavedReq = 0;
  }

  alarm() {
    this.alarmPending = false;
    this.st.requests += 1; // an alarm invocation is a DO request
    if (this.unsaved > 0) this.flush();
  }

  roll(now) {
    const day = utcDay(now);
    if (this.st.day !== day) {
      this.st = fresh(day);
      this.save(0, true);
    }
  }

  checkFault() {
    if (this.fault) throw new Error("injected governor fault (TEST_MODE)");
  }

  // Limits that protect DO requests, bytes and SQLite writes; these also
  // stop active rooms. `extra` = requests the caller is about to cause.
  spentReason(extra = 0) {
    const c = this.cfg, s = this.st;
    if (s.requests + extra > c.requestBudget) return "requests";
    if (c.bytesBudget > 0 && s.bytes >= c.bytesBudget) return "bytes";
    if (s.rows >= c.rowsBudget) return "rows";
    return null;
  }

  takeToken(key, now) {
    const { ratePerMin, rateBurst, rateMaxKeys } = this.cfg;
    const rate = ratePerMin / 60000; // tokens per ms
    let b = this.buckets.get(key);
    if (b) {
      this.buckets.delete(key); // re-insert below: Map order = least recently used first
      b.tokens = Math.min(rateBurst, b.tokens + (now - b.ts) * rate);
      b.ts = now;
    } else {
      if (this.buckets.size >= rateMaxKeys) this.evict(now, rate);
      b = { tokens: rateBurst, ts: now };
    }
    let retry = 0;
    if (b.tokens >= 1) b.tokens -= 1;
    else retry = Math.max(1, Math.ceil((1 - b.tokens) / rate / 1000));
    this.buckets.set(key, b);
    return retry;
  }

  evict(now, rate) {
    // Drop buckets that have refilled completely (they carry no state),
    // then the least recently used ones, so memory stays bounded.
    for (const [k, b] of this.buckets) {
      if (b.tokens + (now - b.ts) * rate >= this.cfg.rateBurst) this.buckets.delete(k);
    }
    while (this.buckets.size >= this.cfg.rateMaxKeys) {
      this.buckets.delete(this.buckets.keys().next().value);
    }
  }

  // Called once per WebSocket upgrade, before the room is touched.
  admit(ipKey) {
    this.checkFault();
    const now = this.now();
    this.roll(now);
    this.st.requests += 1; // this RPC is itself a DO request
    const c = this.cfg, s = this.st;
    // Admitting causes one more DO request (the room fetch).
    const reason = this.spentReason(1) ?? (s.upgrades + 1 > c.upgradeBudget ? "upgrades" : null);
    if (reason) {
      this.save(1);
      return { ok: false, error: "quota_exhausted", reason, retry_after_s: secondsToUtcMidnight(now) };
    }
    const retry = this.takeToken(String(ipKey), now);
    if (retry > 0) {
      this.save(1);
      return { ok: false, error: "rate_limited", retry_after_s: retry };
    }
    s.upgrades += 1;
    s.requests += 1; // the room fetch that follows
    this.save(2);
    return { ok: true, day: s.day };
  }

  // Rooms report usage in batches. Positive deltas always count (even if
  // the room started on an earlier day: conservative); refunds (negative
  // deltas) only apply to the day they were charged on.
  report(delta) {
    this.checkFault();
    const now = this.now();
    this.roll(now);
    const s = this.st;
    s.requests += 1; // this RPC
    const msgs = Number(delta?.msgs) || 0, bytes = Number(delta?.bytes) || 0, rows = Number(delta?.rows) || 0;
    const sameDay = delta?.day === s.day;
    if (msgs > 0 || sameDay) s.requests = Math.max(0, s.requests + msgs / this.cfg.msgRatio);
    if (bytes > 0 || sameDay) s.bytes = Math.max(0, s.bytes + bytes);
    if (rows > 0) s.rows += rows;
    this.save(1 + Math.abs(msgs) / this.cfg.msgRatio);
    // Exhausted once not even one more request fits.
    const reason = this.spentReason(1);
    return reason
      ? { ok: false, error: "quota_exhausted", reason, day: s.day, retry_after_s: secondsToUtcMidnight(now) }
      : { ok: true, day: s.day };
  }

  // ---- TEST_MODE-only controls (the Worker only routes these in TEST_MODE) ----
  testState() {
    if (!this.test) throw new Error("not in TEST_MODE");
    const now = this.now();
    this.roll(now);
    return { ...this.st, now_ms: now, offset_ms: this.offsetMs, fault: this.fault, buckets: this.buckets.size, cfg: this.cfg };
  }

  testClock(offsetS) {
    if (!this.test) throw new Error("not in TEST_MODE");
    this.offsetMs = Math.trunc(Number(offsetS) * 1000) || 0;
    this.ctx.storage.kv.put("clock_offset_ms", this.offsetMs);
    return this.testState();
  }

  testFault(mode) {
    if (!this.test) throw new Error("not in TEST_MODE");
    this.fault = mode === "throw" ? "throw" : null;
    this.ctx.storage.kv.put("fault", this.fault);
    return { fault: this.fault };
  }
}
