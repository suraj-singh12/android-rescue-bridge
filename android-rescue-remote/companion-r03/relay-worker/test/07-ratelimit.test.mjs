// Per-client-IP token bucket on upgrades (defaults: 30/min, burst 10),
// recovery after refill, per-IP isolation, bounded memory, no raw IPs held.
import { before, after } from "node:test";
import assert from "node:assert/strict";
import { startRelay, upgrade, getJSON, rtest, route, sleep, suiteName } from "./harness.mjs";

const S = suiteName(import.meta.url);
const KEY = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8";
let relay, small;

before(async () => {
  [relay, small] = await Promise.all([
    startRelay({ RELAY_ENABLED: "1", TEST_MODE: "1", RELAY_KEY: KEY }, "ratelimit"), // default 30/min, burst 10
    startRelay({ RELAY_ENABLED: "1", TEST_MODE: "1", RELAY_KEY: KEY, RATE_LIMIT_MAX_KEYS: "50" }, "ratelimit-keys"),
  ]);
});
after(() => { relay?.stop(); small?.stop(); });

const up = (r, ip) => upgrade(`${r.http}/v1/sig/${route()}?role=phone`, { "X-Test-Client-IP": ip });

rtest(S, "burst of 10 admitted, 11th gets 429 rate_limited with Retry-After; other IPs unaffected; recovers after refill", async (d) => {
  const IP = "198.51.100.7"; // TEST-NET-2 documentation address
  const statuses = [];
  for (let i = 0; i < 10; i++) statuses.push((await up(relay, IP)).status);
  const limited = await up(relay, IP);
  const other = await up(relay, "203.0.113.9");
  d.burst_statuses = statuses;
  d.limited = { status: limited.status, body: limited.json, retry_after_header: limited.headers["retry-after"] };
  d.other_ip_status = other.status;
  assert.deepEqual(statuses, Array(10).fill(101));
  assert.equal(limited.status, 429);
  assert.equal(limited.json.error, "rate_limited");
  assert.equal(String(limited.json.retry_after_s), limited.headers["retry-after"]);
  assert.ok(limited.json.retry_after_s >= 1 && limited.json.retry_after_s <= 2, "30/min refills 1 token per 2 s");
  assert.equal(other.status, 101);
  const again = await up(relay, IP);
  d.immediate_retry_status = again.status;
  assert.equal(again.status, 429);
  await sleep(limited.json.retry_after_s * 1000 + 300);
  const recovered = await up(relay, IP);
  const second = await up(relay, IP);
  d.after_wait = { recovered: recovered.status, next: second.status };
  assert.equal(recovered.status, 101);
  assert.equal(second.status, 429, "only one token refilled");
});

rtest(S, "rate-limit memory is bounded (RATE_LIMIT_MAX_KEYS) and holds no raw IPs", async (d) => {
  const ips = Array.from({ length: 120 }, (_, i) => `192.0.2.${i}`); // TEST-NET-1
  for (const ip of ips) assert.equal((await up(small, ip)).status, 101);
  const st = await getJSON(`${small.http}/test/state`);
  d.buckets = st.json.buckets;
  d.max_keys = st.json.cfg.rateMaxKeys;
  const logs = small.log.join("\n") + st.text;
  d.raw_ip_in_state_or_logs = ips.some((ip) => logs.includes(ip));
  assert.ok(d.buckets <= 50);
  assert.equal(d.raw_ip_in_state_or_logs, false);
});
