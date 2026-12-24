// Desktop admission tokens, missing-key fail-closed behaviour, and the
// rule that a phone-only room never forwards anything.
import { before, after } from "node:test";
import assert from "node:assert/strict";
import { startRelay, upgrade, openWS, rtest, route, sleep, suiteName } from "./harness.mjs";
import { mintToken, keyFromB64url } from "../scripts/mint-token.mjs";
import { verifyToken } from "../src/token.js";

const S = suiteName(import.meta.url);
const KEY = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8"; // bytes 0x00..0x1f (test only)
const OTHER_KEY = "Hx4dHBsaGRgXFhUUExIREA8ODQwLCgkIBwYFBAMCAQA"; // bytes 0x1f..0x00
const K = keyFromB64url(KEY);
const nowS = () => Math.floor(Date.now() / 1000);
// Same 2 data bits as c, but non-zero padding bits: decodes to the same bytes.
const B64U = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
const nonCanonical = (c) => B64U[(B64U.indexOf(c) & 0x30) | 1];

// Worked example from docs/RELAY_PROTOCOL.md.
const EX = { route: "r03ExampleRoute_abc123XYZ", exp: 1798761600 };
const EX_TOKEN = "AAAAAGs27IDzG5LcdciY80_qcJhq6agNPqKV5EAKyUda1pbNMWBx8Q";

let relay, noKeyProd, noKeyTest;
before(async () => {
  [relay, noKeyProd, noKeyTest] = await Promise.all([
    startRelay({ RELAY_ENABLED: "1", TEST_MODE: "1", RELAY_KEY: KEY, RATE_LIMIT_BURST: "1000" }, "token"),
    // RELAY_KEY missing, ALLOW_NO_TOKEN=1 but TEST_MODE=0: must still refuse desktops.
    startRelay({ RELAY_ENABLED: "1", ALLOW_NO_TOKEN: "1" }, "nokey-prod"),
    // RELAY_KEY missing with the explicit local-test bypass.
    startRelay({ RELAY_ENABLED: "1", TEST_MODE: "1", ALLOW_NO_TOKEN: "1", RATE_LIMIT_BURST: "1000" }, "nokey-test"),
  ]);
});
after(() => { relay?.stop(); noKeyProd?.stop(); noKeyTest?.stop(); });

rtest(S, "token format: worked example and JS reference interop", async (d) => {
  const tok = mintToken(K, EX.route, EX.exp);
  const raw = Buffer.from(tok, "base64url");
  d.example = { key: KEY, ...EX, token: tok, exp_hex: raw.subarray(0, 8).toString("hex"), mac_hex: raw.subarray(8).toString("hex"), chars: tok.length, bytes: raw.length };
  assert.equal(tok, EX_TOKEN);
  assert.equal(tok.length, 54);
  assert.equal(raw.length, 40);
  // The Worker's WebCrypto verifier (src/token.js) run under Node.
  const env = { RELAY_KEY: KEY };
  assert.deepEqual(await verifyToken(env, EX.route, tok, EX.exp - 3600), { ok: true, exp: EX.exp });
  assert.equal((await verifyToken(env, EX.route, tok, EX.exp)).reason, "expired");
  // R0.4 SR-07: only the canonical encoding is accepted.
  assert.equal((await verifyToken(env, EX.route, tok.slice(0, 53) + nonCanonical(tok[53]), EX.exp - 3600)).reason, "malformed");
  assert.equal((await verifyToken(env, EX.route, tok, EX.exp - 86401)).reason, "too_far_future");
  assert.equal((await verifyToken(env, EX.route + "x", tok, EX.exp - 3600)).reason, "bad_mac");
  assert.equal((await verifyToken({ RELAY_KEY: OTHER_KEY }, EX.route, tok, EX.exp - 3600)).reason, "bad_mac");
});

const desk = (rt, tok) => `${relay.http}/v1/data/${rt}?role=desktop${tok === undefined ? "" : `&tok=${encodeURIComponent(tok)}`}`;

rtest(S, "token: valid / wrong key / wrong route / expired / too far / missing / malformed", async (d) => {
  const rt = route();
  const now = nowS();
  const valid = mintToken(K, rt, now + 600);
  const cases = {
    valid: { tok: valid, want: 101 },
    valid_sig_channel: { url: `${relay.http}/v1/sig/${rt}?role=desktop&tok=${valid}`, want: 101 },
    valid_near_24h: { tok: mintToken(K, rt, now + 86400 - 30), want: 101 },
    wrong_key: { tok: mintToken(keyFromB64url(OTHER_KEY), rt, now + 600), want: 403, reason: "bad_mac" },
    wrong_route: { tok: mintToken(K, route(), now + 600), want: 403, reason: "bad_mac" },
    expired: { tok: mintToken(K, rt, now - 1), want: 403, reason: "expired" },
    too_far_future: { tok: mintToken(K, rt, now + 86400 + 120), want: 403, reason: "too_far_future" },
    missing: { tok: undefined, want: 403, reason: "missing" },
    empty: { tok: "", want: 403, reason: "missing" },
    truncated: { tok: valid.slice(0, 53), want: 403, reason: "malformed" },
    padded: { tok: valid + "==", want: 403, reason: "malformed" },
    bad_chars: { tok: valid.slice(0, 50) + "+/+/", want: 403, reason: "malformed" },
    // Index 30 lies inside the MAC and carries 6 data bits, so any other
    // character changes the decoded MAC (R0.3 flipped the last character,
    // whose low 4 bits are padding: the test passed only by chance).
    flipped_mac_bit: { tok: valid.slice(0, 30) + (valid[30] === "A" ? "B" : "A") + valid.slice(31), want: 403, reason: "bad_mac" },
    non_canonical_last_char: { tok: valid.slice(0, 53) + nonCanonical(valid[53]), want: 403, reason: "malformed" },
    exp_tampered: { tok: Buffer.concat([Buffer.from([0, 0, 0, 0]), Buffer.from(valid, "base64url").subarray(4, 7), Buffer.from([1]), Buffer.from(valid, "base64url").subarray(8)]).toString("base64url"), want: 403 },
  };
  d.cases = {};
  for (const [name, c] of Object.entries(cases)) {
    const r = await upgrade(c.url ?? desk(rt, c.tok));
    d.cases[name] = { status: r.status, body: r.json };
    assert.equal(r.status, c.want, name);
    if (c.want === 403) {
      assert.equal(r.json.error, "bad_token", name);
      if (c.reason) assert.equal(r.json.detail, c.reason, name);
    }
  }
});

rtest(S, "token: phone role needs no token", async (d) => {
  const r = await upgrade(`${relay.http}/v1/data/${route()}?role=phone`);
  d.status = r.status;
  assert.equal(r.status, 101);
});

rtest(S, "missing RELAY_KEY: desktops refused unless TEST_MODE=1 and ALLOW_NO_TOKEN=1", async (d) => {
  const rt = route();
  const prod = await upgrade(`${noKeyProd.http}/v1/data/${rt}?role=desktop`);
  const prodTok = await upgrade(`${noKeyProd.http}/v1/data/${rt}?role=desktop&tok=${mintToken(K, rt, nowS() + 600)}`);
  const prodPhone = await upgrade(`${noKeyProd.http}/v1/data/${rt}?role=phone`);
  const test = await upgrade(`${noKeyTest.http}/v1/data/${rt}?role=desktop`);
  d.prod_no_tok = { status: prod.status, body: prod.json };
  d.prod_with_tok = { status: prodTok.status, body: prodTok.json };
  d.prod_phone = { status: prodPhone.status };
  d.test_bypass = { status: test.status };
  assert.equal(prod.status, 503);
  assert.equal(prod.json.error, "relay_misconfigured");
  assert.equal(prodTok.status, 503);
  assert.equal(prodPhone.status, 101);
  assert.equal(test.status, 101);
});

rtest(S, "phone-only room never forwards (no token-holding desktop)", async (d) => {
  const rt = route();
  const phoneSig = await openWS(`${relay.ws}/v1/sig/${rt}?role=phone`);
  const phoneData = await openWS(`${relay.ws}/v1/data/${rt}?role=phone`);
  d.phone_sig_first = await phoneSig.nextJSON();
  d.phone_data_first = await phoneData.nextJSON();
  // A would-be desktop without a valid token is refused at the Worker.
  const intruder = await upgrade(`${relay.http}/v1/data/${rt}?role=desktop&tok=${mintToken(keyFromB64url(OTHER_KEY), rt, nowS() + 600)}`);
  d.intruder_status = intruder.status;
  // An observer on the phone role only replaces the phone (no forwarding to it).
  const observer = await openWS(`${relay.ws}/v1/sig/${rt}?role=phone`);
  d.observer_first = await observer.nextJSON();
  d.phone_sig_closed = await phoneSig.waitClose();
  observer.send(JSON.stringify({ t: "offer", sdp: "synthetic" }));
  phoneData.send(new Uint8Array(1024));
  d.phone_data_closed = await phoneData.waitClose();
  await sleep(300);
  d.observer_pending_messages = observer.received;
  assert.equal(d.phone_sig_first.t, "waiting");
  assert.equal(d.phone_data_first.t, "waiting");
  assert.equal(intruder.status, 403);
  assert.equal(d.observer_first.t, "waiting");
  assert.equal(d.phone_sig_closed.code, 4009);
  assert.equal(d.phone_data_closed.code, 4002, "data with no paired desktop is closed, not forwarded");
  assert.equal(observer.received, 0);
  observer.close();
});

rtest(S, "token-holding desktop pairs with phone and forwards both ways", async (d) => {
  const rt = route();
  const phone = await openWS(`${relay.ws}/v1/data/${rt}?role=phone`);
  assert.equal((await phone.nextJSON()).t, "waiting");
  const desktop = await openWS(desk(rt, mintToken(K, rt, nowS() + 600)).replace("http", "ws"));
  d.desktop_first = await desktop.nextJSON();
  d.phone_second = await phone.nextJSON();
  phone.send(new Uint8Array([1, 2, 3]));
  const got = await desktop.next();
  desktop.send(new Uint8Array([9]));
  const back = await phone.next();
  d.forwarded = [...got];
  d.back = [...back];
  assert.equal(d.desktop_first.t, "paired");
  assert.equal(d.phone_second.t, "paired");
  assert.deepEqual(d.forwarded, [1, 2, 3]);
  assert.deepEqual(d.back, [9]);
  phone.close(); desktop.close();
});
