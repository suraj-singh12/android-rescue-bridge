// Pairing and ordered forwarding after the v0.3 changes, plus the R0.2
// behaviours that must be preserved (1009, 4009, ping/pong, signaling).
import { before, after } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { startRelay, upgrade, openWS, getJSON, rtest, route, suiteName } from "./harness.mjs";
import { mintToken, keyFromB64url } from "../scripts/mint-token.mjs";

const S = suiteName(import.meta.url);
const KEY = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8";
const K = keyFromB64url(KEY);
let relay;

before(async () => {
  relay = await startRelay({ RELAY_ENABLED: "1", TEST_MODE: "1", RELAY_KEY: KEY, RATE_LIMIT_BURST: "1000" }, "relay");
});
after(() => relay?.stop());

const tok = (rt) => mintToken(K, rt, Math.floor(Date.now() / 1000) + 3600);
const wsUrl = (kind, rt, role) => `${relay.ws}/v1/${kind}/${rt}?role=${role}${role === "desktop" ? `&tok=${tok(rt)}` : ""}`;

async function pair(kind, rt = route()) {
  const phone = await openWS(wsUrl(kind, rt, "phone"));
  assert.equal((await phone.nextJSON()).t, "waiting");
  const desktop = await openWS(wsUrl(kind, rt, "desktop"));
  assert.equal((await desktop.nextJSON()).t, "paired");
  assert.equal((await phone.nextJSON()).t, "paired");
  return { rt, phone, desktop };
}

// Deterministic synthetic bytes (xorshift32), chunk i carries its index.
function chunk(i, size) {
  const b = new Uint8Array(size);
  let x = (i + 1) * 2654435761 >>> 0;
  for (let j = 0; j < size; j += 4) {
    x ^= x << 13; x >>>= 0; x ^= x >>> 17; x ^= x << 5; x >>>= 0;
    b[j] = x & 255; b[j + 1] = (x >>> 8) & 255; b[j + 2] = (x >>> 16) & 255; b[j + 3] = x >>> 24;
  }
  new DataView(b.buffer).setUint32(0, i);
  return b;
}

rtest(S, "ordered binary forwarding: 32 MiB in 256 KiB messages, credit window 4 MiB, ack per 1 MiB, SHA-256 match", async (d) => {
  const TOTAL = 32 * 1024 * 1024, MSG = 256 * 1024, WINDOW = 4 * 1024 * 1024, ACK_EVERY = 1024 * 1024;
  const before = (await getJSON(`${relay.http}/test/state`)).json;
  const { phone, desktop } = await pair("data");
  const sent = createHash("sha256"), recv = createHash("sha256");
  let received = 0, acked = 0, unacked = 0, expectIdx = 0, outOfOrder = 0, acks = 0;
  const done = new Promise((resolve, reject) => {
    desktop.onBinary = (m) => {
      if (new DataView(m.buffer, m.byteOffset).getUint32(0) !== expectIdx) outOfOrder++;
      expectIdx++;
      recv.update(m);
      received += m.byteLength;
      unacked += m.byteLength;
      if (unacked >= ACK_EVERY || received === TOTAL) {
        desktop.send(JSON.stringify({ t: "ack", n: unacked })); // client-level credit (opaque to the relay)
        acks++;
        unacked = 0;
      }
      if (received === TOTAL) resolve();
    };
    desktop.ws.addEventListener("close", (e) => reject(new Error(`desktop closed ${e.code}`)));
  });
  let wake;
  phone.ws.addEventListener("message", (e) => {
    if (typeof e.data === "string") { const m = JSON.parse(e.data); if (m.t === "ack") { acked += m.n; wake?.(); } }
  });
  const t0 = Date.now();
  let off = 0, i = 0;
  while (off < TOTAL) {
    while (off - acked >= WINDOW) await new Promise((r) => (wake = r));
    const c = chunk(i++, MSG);
    sent.update(c);
    phone.send(c);
    off += MSG;
  }
  await done;
  const ms = Date.now() - t0;
  const after = (await getJSON(`${relay.http}/test/state`)).json;
  Object.assign(d, {
    bytes: received, messages: i, acks, out_of_order: outOfOrder, ms, mib_s: +(TOTAL / 1048576 / (ms / 1000)).toFixed(1),
    sha256_sent: sent.digest("hex"), sha256_recv: recv.digest("hex"),
    governor_requests_delta: after.requests - before.requests, governor_bytes_delta: after.bytes - before.bytes,
  });
  assert.equal(d.out_of_order, 0);
  assert.equal(d.sha256_recv, d.sha256_sent);
  // Governor saw at least every incoming message (prepaid in batches of 1000).
  assert.ok(d.governor_requests_delta >= i + acks + 4, `governor counted ${d.governor_requests_delta}`);
  phone.close(); desktop.close();
});

rtest(S, "message larger than MAX_MESSAGE_BYTES closes with 1009", async (d) => {
  const { phone, desktop } = await pair("data");
  phone.send(new Uint8Array(1024 * 1024 + 1));
  d.close = await phone.waitClose();
  assert.equal(d.close.code, 1009);
  desktop.close();
});

rtest(S, "reconnecting role replaces the old socket with 4009 (sig and data)", async (d) => {
  const rt = route();
  const s1 = await openWS(wsUrl("sig", rt, "phone"));
  await s1.next();
  const s2 = await openWS(wsUrl("sig", rt, "phone"));
  await s2.next();
  d.sig = await s1.waitClose();
  const { phone, desktop } = await pair("data");
  const desktop2 = await openWS(wsUrl("data", phone.ws.url.match(/data\/([^?]+)/)[1], "desktop"));
  d.data_old_desktop = await desktop.waitClose();
  d.data_partner = await phone.waitClose();
  assert.equal(d.sig.code, 4009);
  assert.equal(d.data_old_desktop.code, 4009);
  assert.equal(d.data_partner.code, 4002, "single-use pairing: the partner of a replaced socket is retired");
  s2.close(); desktop2.close();
});

rtest(S, "signaling forwards text both ways; ping auto-responds pong; peer_left on close", async (d) => {
  const g0 = (await getJSON(`${relay.http}/test/state`)).json.requests;
  const { phone, desktop } = await pair("sig");
  phone.send(JSON.stringify({ t: "offer", sdp: "synthetic-offer" }));
  d.desktop_got = await desktop.nextJSON();
  desktop.send(JSON.stringify({ t: "answer", sdp: "synthetic-answer" }));
  d.phone_got = await phone.nextJSON();
  phone.send("ping");
  d.ping_reply = await phone.next();
  desktop.close();
  d.phone_after_close = await phone.nextJSON();
  // Small first prepaid batch (REPORT_FIRST_MSGS=16): a signaling-only room
  // is charged tens of requests, not a 1,000-message batch.
  d.governor_requests_delta = (await getJSON(`${relay.http}/test/state`)).json.requests - g0;
  assert.ok(d.governor_requests_delta <= 2 * 2 + 16 + 2, `charged ${d.governor_requests_delta}`);
  assert.equal(d.desktop_got.sdp, "synthetic-offer");
  assert.equal(d.phone_got.sdp, "synthetic-answer");
  assert.equal(d.ping_reply, "pong");
  assert.equal(d.phone_after_close.t, "peer_left");
  phone.close();
});

rtest(S, "error contract: 404 / 426 / 400 are JSON bad_request", async (d) => {
  const rt = route();
  const nf = await getJSON(`${relay.http}/v1/data/short?role=phone`);
  const nu = await getJSON(`${relay.http}/v1/data/${rt}?role=phone`);
  const br = await upgrade(`${relay.http}/v1/data/${rt}?role=admin`);
  d.not_found = { status: nf.status, body: nf.json };
  d.no_upgrade = { status: nu.status, body: nu.json };
  d.bad_role = { status: br.status, body: br.json };
  assert.equal(nf.status, 404); assert.equal(nf.json.error, "bad_request");
  assert.equal(nu.status, 426); assert.equal(nu.json.error, "bad_request");
  assert.equal(br.status, 400); assert.equal(br.json.error, "bad_request");
});
