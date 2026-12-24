// Fail-closed paths: a governor that throws refuses new upgrades and stops
// active data sockets; the existing TEST_MODE platform-quota simulation
// (/test/quota, "error code: 1027") still works.
import { before, after } from "node:test";
import assert from "node:assert/strict";
import { startRelay, upgrade, openWS, getJSON, rtest, route, sleep, suiteName } from "./harness.mjs";
import { mintToken, keyFromB64url } from "../scripts/mint-token.mjs";

const S = suiteName(import.meta.url);
const KEY = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8";
const K = keyFromB64url(KEY);
let relay;

before(async () => {
  relay = await startRelay({ RELAY_ENABLED: "1", TEST_MODE: "1", RELAY_KEY: KEY, RATE_LIMIT_BURST: "1000", REPORT_EVERY_MSGS: "5" }, "fault");
});
after(() => relay?.stop());

const q = (rt, role) => `?role=${role}${role === "desktop" ? `&tok=${mintToken(K, rt, Math.floor(Date.now() / 1000) + 600)}` : ""}`;

async function pair(rt) {
  const phone = await openWS(`${relay.ws}/v1/data/${rt}${q(rt, "phone")}`);
  await phone.next();
  const desktop = await openWS(`${relay.ws}/v1/data/${rt}${q(rt, "desktop")}`);
  await desktop.next();
  await phone.next();
  desktop.onBinary = () => {};
  return { phone, desktop };
}

async function pump(ws, max) {
  let n = 0;
  while (!ws.closed && n < max) { ws.send(new Uint8Array(128)); n++; await sleep(5); }
  return n;
}

rtest(S, "governor exception: new upgrades 503 quota_unavailable, active data sockets closed 4029", async (d) => {
  const { phone, desktop } = await pair(route());
  d.fault_on = (await getJSON(`${relay.http}/test/fault?governor=throw`)).json;
  d.messages_sent = await pump(phone, 200);
  d.phone_close = await phone.waitClose();
  d.desktop_close = await desktop.waitClose();
  const r = await upgrade(`${relay.http}/v1/data/${route()}?role=phone`);
  d.refused = { status: r.status, body: r.json, retry_after_header: r.headers["retry-after"] };
  d.fault_off = (await getJSON(`${relay.http}/test/fault?governor=off`)).json;
  const r2 = await upgrade(`${relay.http}/v1/data/${route()}?role=phone`);
  d.after_recovery_status = r2.status;
  assert.equal(d.phone_close.code, 4029);
  assert.equal(d.desktop_close.code, 4029);
  assert.ok(d.messages_sent <= 12);
  assert.equal(r.status, 503);
  assert.equal(r.json.error, "quota_unavailable");
  assert.ok(Number(r.headers["retry-after"]) > 0);
  assert.equal(r2.status, 101);
});

rtest(S, "simulated platform exhaustion (/test/quota): 429 'error code: 1027', active sockets closed 4029, reset restores", async (d) => {
  const { phone, desktop } = await pair(route());
  d.set = (await getJSON(`${relay.http}/test/quota?state=exhausted`)).json;
  const r = await upgrade(`${relay.http}/v1/data/${route()}?role=phone`);
  d.refused = { status: r.status, body: r.body.trim() };
  d.messages_sent = await pump(phone, 300);
  d.phone_close = await phone.waitClose();
  d.reset = (await getJSON(`${relay.http}/test/quota?state=ok`)).json;
  const r2 = await upgrade(`${relay.http}/v1/data/${route()}?role=phone`);
  d.after_reset_status = r2.status;
  assert.equal(r.status, 429);
  assert.match(r.body, /error code: 1027/);
  assert.equal(d.phone_close.code, 4029);
  assert.equal(r2.status, 101);
  desktop.close();
});
