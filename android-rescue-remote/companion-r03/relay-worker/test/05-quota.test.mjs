// Quota governor with tiny budgets: admission refused with retry_after,
// active data sockets closed 4029, UTC-day rollover (via /test/clock)
// restores admission, and the upgrade budget.
import { before, after } from "node:test";
import assert from "node:assert/strict";
import { startRelay, upgrade, openWS, getJSON, rtest, route, sleep, suiteName } from "./harness.mjs";
import { mintToken, keyFromB64url } from "../scripts/mint-token.mjs";

const S = suiteName(import.meta.url);
const KEY = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8";
const K = keyFromB64url(KEY);
let relay;

before(async () => {
  relay = await startRelay({ RELAY_ENABLED: "1", TEST_MODE: "1", RELAY_KEY: KEY, RATE_LIMIT_BURST: "1000",
    DAILY_REQUEST_BUDGET: "50", DAILY_UPGRADE_BUDGET: "8", REPORT_EVERY_MSGS: "5", QUOTA_PERSIST_EVERY: "1" }, "quota");
});
after(() => relay?.stop());

const q = (rt, role) => `?role=${role}${role === "desktop" ? `&tok=${mintToken(K, rt, Math.floor(Date.now() / 1000) + 600)}` : ""}`;
const state = async () => (await getJSON(`${relay.http}/test/state`)).json;

async function pair(kind, rt) {
  const phone = await openWS(`${relay.ws}/v1/${kind}/${rt}${q(rt, "phone")}`);
  await phone.next();
  const desktop = await openWS(`${relay.ws}/v1/${kind}/${rt}${q(rt, "desktop")}`);
  await desktop.next();
  await phone.next();
  return { phone, desktop };
}

rtest(S, "request budget: active data sockets closed 4029, new upgrades 503 quota_exhausted with Retry-After until 00:00 UTC", async (d) => {
  const rt = route();
  const sig = await pair("sig", rt);
  const data = await pair("data", rt);
  d.state_after_pairing = await state();
  let sent = 0;
  data.desktop.onBinary = () => {};
  while (!data.phone.closed && sent < 500) {
    data.phone.send(new Uint8Array(256));
    sent++;
    await sleep(5);
  }
  d.messages_sent_before_close = sent;
  d.phone_close = await data.phone.waitClose();
  d.desktop_close = await data.desktop.waitClose();
  const st = await state();
  d.state_exhausted = { requests: st.requests, upgrades: st.upgrades, day: st.day };
  const r = await upgrade(`${relay.http}/v1/data/${route()}${q(rt, "phone")}`);
  d.refused = { status: r.status, body: r.json, retry_after_header: r.headers["retry-after"] };
  // Expected seconds to the next 00:00 UTC in the governor's clock.
  const now = st.now_ms;
  const midnight = Date.UTC(new Date(now).getUTCFullYear(), new Date(now).getUTCMonth(), new Date(now).getUTCDate() + 1);
  d.expected_retry_after_s = Math.ceil((midnight - now) / 1000);
  // Signaling sockets are not closed by the governor (see docs/RELAY.md).
  d.sig_still_open = sig.phone.closed === null && sig.desktop.closed === null;
  assert.equal(d.phone_close.code, 4029);
  assert.equal(d.desktop_close.code, 4029);
  assert.ok(sent < 60, `closed after ${sent} messages`);
  assert.equal(r.status, 503);
  assert.equal(r.json.error, "quota_exhausted");
  assert.equal(r.json.detail, "requests");
  assert.equal(String(r.json.retry_after_s), r.headers["retry-after"]);
  assert.ok(Math.abs(r.json.retry_after_s - d.expected_retry_after_s) <= 5);
  assert.ok(d.sig_still_open);
  sig.phone.close(); sig.desktop.close();
});

rtest(S, "day rollover via /test/clock restores admission; counters reset", async (d) => {
  const st = await state();
  const r0 = await upgrade(`${relay.http}/v1/data/${route()}?role=phone`);
  const nextDay = Math.ceil((Date.UTC(new Date(st.now_ms).getUTCFullYear(), new Date(st.now_ms).getUTCMonth(), new Date(st.now_ms).getUTCDate() + 1) - Date.now()) / 1000) + 5;
  const c = await getJSON(`${relay.http}/test/clock?offset_s=${nextDay}`);
  const r1 = await upgrade(`${relay.http}/v1/data/${route()}?role=phone`);
  const st2 = await state();
  d.before = { day: st.day, requests: st.requests, refused_status: r0.status };
  d.clock = { day: c.json.day, offset_ms: c.json.offset_ms };
  d.after = { day: st2.day, requests: st2.requests, upgrades: st2.upgrades, admitted_status: r1.status };
  assert.equal(r0.status, 503);
  assert.notEqual(st2.day, st.day);
  assert.equal(r1.status, 101);
  assert.ok(st2.requests <= 6, `requests after rollover: ${st2.requests}`);
});

rtest(S, "upgrade budget: the (budget+1)th upgrade of the day is refused", async (d) => {
  const st = await state();
  const statuses = [];
  for (let i = st.upgrades; i < 8 + 1; i++) {
    const r = await upgrade(`${relay.http}/v1/sig/${route()}?role=phone`);
    statuses.push(r.status);
    if (r.status !== 101) { d.refusal = r.json; break; }
  }
  d.starting_upgrades = st.upgrades;
  d.statuses = statuses;
  assert.equal(statuses.at(-1), 503);
  assert.equal(d.refusal.error, "quota_exhausted");
  assert.equal(d.refusal.detail, "upgrades");
  assert.equal(statuses.filter((s) => s === 101).length, 8 - st.upgrades);
});
