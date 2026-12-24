// Per-room bounds kept from R0.2: byte budget (4008, then HTTP 429
// room_budget) and lifetime (4004, then HTTP 410 room_expired).
import { before, after } from "node:test";
import assert from "node:assert/strict";
import { startRelay, upgrade, openWS, rtest, route, sleep, suiteName } from "./harness.mjs";
import { mintToken, keyFromB64url } from "../scripts/mint-token.mjs";

const S = suiteName(import.meta.url);
const KEY = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8";
const K = keyFromB64url(KEY);
let budgetRelay, lifeRelay;

before(async () => {
  const base = { RELAY_ENABLED: "1", TEST_MODE: "1", RELAY_KEY: KEY, RATE_LIMIT_BURST: "1000" };
  [budgetRelay, lifeRelay] = await Promise.all([
    startRelay({ ...base, MAX_ROOM_BYTES: String(4 * 1024 * 1024) }, "limits-bytes"),
    startRelay({ ...base, MAX_ROOM_SECONDS: "3" }, "limits-life"),
  ]);
});
after(() => { budgetRelay?.stop(); lifeRelay?.stop(); });

const q = (rt, role) => `?role=${role}${role === "desktop" ? `&tok=${mintToken(K, rt, Math.floor(Date.now() / 1000) + 600)}` : ""}`;

async function pair(relay, rt) {
  const phone = await openWS(`${relay.ws}/v1/data/${rt}${q(rt, "phone")}`);
  await phone.next();
  const desktop = await openWS(`${relay.ws}/v1/data/${rt}${q(rt, "desktop")}`);
  await desktop.next();
  await phone.next();
  return { phone, desktop };
}

rtest(S, "room byte budget: data sockets closed 4008, new data upgrade gets 429 room_budget", async (d) => {
  const relay = budgetRelay, rt = route();
  const { phone, desktop } = await pair(relay, rt);
  for (let i = 0; i < 5; i++) phone.send(new Uint8Array(1024 * 1024));
  d.phone = await phone.waitClose();
  d.desktop = await desktop.waitClose();
  const r = await upgrade(`${relay.http}/v1/data/${rt}${q(rt, "phone")}`);
  d.reconnect = { status: r.status, body: r.json };
  assert.equal(d.phone.code, 4008);
  assert.equal(d.desktop.code, 4008);
  assert.equal(r.status, 429);
  assert.equal(r.json.error, "room_budget");
});

rtest(S, "room lifetime: message after expiry closes 4004, new upgrade gets 410 room_expired", async (d) => {
  const relay = lifeRelay, rt = route();
  const { phone, desktop } = await pair(relay, rt);
  await sleep(3500);
  phone.send(new Uint8Array(16));
  d.phone = await phone.waitClose();
  const r = await upgrade(`${relay.http}/v1/sig/${rt}${q(rt, "desktop")}`);
  d.reconnect = { status: r.status, body: r.json };
  assert.equal(d.phone.code, 4004);
  assert.equal(r.status, 410);
  assert.equal(r.json.error, "room_expired");
  desktop.close();
});
