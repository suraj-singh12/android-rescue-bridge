// Admission tokens for the desktop role (relay v0.3).
//
//   tok = base64url_nopad( exp_be64 || HMAC-SHA256(K, "arr-relay-v1|" + route + "|" + exp_decimal) )
//
//   exp_be64     exp as an unsigned 64-bit big-endian integer (8 bytes), Unix seconds
//   exp_decimal  the same exp as ASCII decimal, no sign, no leading zeros
//   K            the bytes obtained by base64url-decoding RELAY_KEY (>= 32 bytes)
//
// 40 bytes total, so a well-formed token is exactly 54 base64url characters.
// See docs/RELAY_PROTOCOL.md for a worked example.

export const TOKEN_LABEL = "arr-relay-v1|";
export const TOKEN_MAX_TTL_S = 24 * 3600;
export const TOKEN_CHARS = 54;
const MIN_KEY_BYTES = 32;

const enc = new TextEncoder();

export function b64urlDecode(s) {
  if (typeof s !== "string" || !/^[A-Za-z0-9_-]*$/.test(s) || s.length % 4 === 1) return null;
  const b64 = s.replace(/-/g, "+").replace(/_/g, "/") + "===".slice((s.length + 3) % 4);
  try {
    const bin = atob(b64);
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  } catch {
    return null;
  }
}

export function b64urlEncode(bytes) {
  let bin = "";
  for (const x of bytes) bin += String.fromCharCode(x);
  return btoa(bin).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

// Returns raw key bytes, or null if RELAY_KEY is absent or too short.
export function relayKeyBytes(env) {
  const k = b64urlDecode((env.RELAY_KEY ?? "").trim());
  return k && k.length >= MIN_KEY_BYTES ? k : null;
}

const keyCache = new Map(); // RELAY_KEY string -> Promise<CryptoKey>

function hmacKey(env) {
  const raw = env.RELAY_KEY;
  let p = keyCache.get(raw);
  if (!p) {
    const bytes = relayKeyBytes(env);
    p = crypto.subtle.importKey("raw", bytes, { name: "HMAC", hash: "SHA-256" }, false, ["verify", "sign"]);
    if (keyCache.size > 4) keyCache.clear();
    keyCache.set(raw, p);
  }
  return p;
}

// verifyToken never throws. Result: { ok: true, exp } or { ok: false, reason }.
export async function verifyToken(env, route, tok, nowS) {
  try {
    if (!tok) return { ok: false, reason: "missing" };
    if (tok.length !== TOKEN_CHARS) return { ok: false, reason: "malformed" };
    const b = b64urlDecode(tok);
    if (!b || b.length !== 40) return { ok: false, reason: "malformed" };
    // Canonical encoding only: the last character carries 4 unused bits, so
    // without this check 16 different strings decode to the same token.
    if (b64urlEncode(b) !== tok) return { ok: false, reason: "malformed" };
    const exp = new DataView(b.buffer, b.byteOffset, 8).getBigUint64(0, false);
    if (exp <= BigInt(nowS)) return { ok: false, reason: "expired" };
    if (exp > BigInt(nowS + TOKEN_MAX_TTL_S)) return { ok: false, reason: "too_far_future" };
    const msg = enc.encode(`${TOKEN_LABEL}${route}|${exp.toString(10)}`);
    const good = await crypto.subtle.verify("HMAC", await hmacKey(env), b.subarray(8), msg);
    return good ? { ok: true, exp: Number(exp) } : { ok: false, reason: "bad_mac" };
  } catch {
    return { ok: false, reason: "error" };
  }
}
