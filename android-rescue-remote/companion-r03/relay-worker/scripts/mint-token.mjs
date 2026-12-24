#!/usr/bin/env node
// Reference implementation of relay v0.3 desktop admission tokens.
// Independent of src/token.js (uses node:crypto), so tests check interop.
//
//   tok = base64url_nopad( exp_be64 || HMAC-SHA256(K, "arr-relay-v1|" + route + "|" + exp_decimal) )
//   K   = base64url-decode(RELAY_KEY), at least 32 bytes
//
// Usage:
//   node scripts/mint-token.mjs --gen-key
//   node scripts/mint-token.mjs --key <RELAY_KEY> --route <route> [--ttl 3600 | --exp <unix_s>]
//   (RELAY_KEY may also come from the environment variable of that name)

import { createHmac, randomBytes } from "node:crypto";
import { fileURLToPath } from "node:url";

export const LABEL = "arr-relay-v1|";

export function keyFromB64url(s) {
  const k = Buffer.from(String(s), "base64url");
  if (k.length < 32) throw new Error("RELAY_KEY must decode to at least 32 bytes");
  return k;
}

export function mintToken(keyBytes, route, exp) {
  const e = BigInt(exp);
  const head = Buffer.alloc(8);
  head.writeBigUInt64BE(e);
  const mac = createHmac("sha256", keyBytes).update(`${LABEL}${route}|${e.toString(10)}`, "utf8").digest();
  return Buffer.concat([head, mac]).toString("base64url");
}

export function genKey() {
  return randomBytes(32).toString("base64url");
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const args = process.argv.slice(2);
  const opt = (n) => { const i = args.indexOf(n); return i >= 0 ? args[i + 1] : undefined; };
  if (args.includes("--gen-key")) {
    console.log(genKey());
    process.exit(0);
  }
  const key = opt("--key") ?? process.env.RELAY_KEY;
  const route = opt("--route");
  if (!key || !route) {
    console.error("usage: mint-token.mjs --key <RELAY_KEY> --route <route> [--ttl s | --exp unix_s] | --gen-key");
    process.exit(2);
  }
  const exp = opt("--exp") ?? Math.floor(Date.now() / 1000) + Number(opt("--ttl") ?? 3600);
  console.log(mintToken(keyFromB64url(key), route, exp));
}
