# Relay wire protocol v0.3

Wire contract between Android Rescue Remote endpoints (Go client) and the relay in `src/`. The v0.2 framing is unchanged. The additions are a desktop admission token, JSON error bodies, `Retry-After`, and new refusal reasons. Every difference from R0.2 is listed under [Changes from R0.2](#changes-from-r02-backward-compatibility).

## Endpoints

| Method / path | Purpose |
|---|---|
| `GET /healthz` | Liveness. Always `200` with JSON `{"ok":true,"version":"0.3.0","enabled":<bool>}`. In TEST_MODE it also lists the room bounds. |
| `GET /v1/sig/{route}?role=phone\|desktop[&tok=…]` (WebSocket upgrade) | Signaling channel: small JSON text messages. |
| `GET /v1/data/{route}?role=phone\|desktop[&tok=…]` (WebSocket upgrade) | Data channel: opaque binary frames (the endpoints' own TLS 1.3 stream) and the endpoints' credit/ack messages. |
| `/test/quota?state=exhausted\|ok`, `/test/clock?offset_s=N`, `/test/fault?governor=throw\|off`, `/test/state` | Only when `TEST_MODE=1` **and** `RELAY_ENABLED=1`. Otherwise these paths fall through to `404 bad_request`, or to `503 relay_disabled` when the relay is disabled. |

- `route` must match `[A-Za-z0-9_-]{22,64}`: a 128-bit or larger capability derived from the invite.
- `role=phone` needs no token.
- `role=desktop` must carry `tok` on **both** `sig` and `data`.
- The token is bound to the route. It is not bound to the channel kind or the role.

### Room behaviour (unchanged from R0.2 unless noted)

- On upgrade, the relay sends the text message `{"t":"waiting"}` or `{"t":"paired"}`. The peer that was already waiting also receives `{"t":"paired"}`.
- **New in v0.3:** a room pairs only with a token-admitted desktop. Phone sockets never get anything forwarded until such a desktop joins. Data sent by a phone without a paired desktop closes that socket with `4002`.
- Data sockets are single-use. Each pairs at most once, with the socket that carries the same internal pair id.
- One live socket per role and kind. A reconnect replaces the old socket (`4009`) and retires that socket's data partner (`4002`).
- Signaling: when a peer closes, the other side receives `{"t":"peer_left"}`.
- Keepalive: the text message `ping` is answered with `pong` by the runtime's auto-response, which does not wake the object.
- Flow control is client-side: credit window plus acks inside the data channel. The relay does not inspect the acks.

## Admission token (desktop role)

Exact byte format:

```
exp      = expiry, Unix seconds (UTC), unsigned integer
exp_be64 = exp as 8 bytes, unsigned big-endian
msg      = UTF-8( "arr-relay-v1|" + route + "|" + decimal(exp) )
           decimal(exp): base-10 ASCII, no sign, no leading zeros, no spaces
K        = base64url-decode(RELAY_KEY)                    (must be >= 32 bytes)
mac      = HMAC-SHA256(K, msg)                            (32 bytes)
tok      = base64url_nopad( exp_be64 || mac )             (40 bytes -> exactly 54 chars)
```

- Alphabet: RFC 4648 §5 (`A–Z a–z 0–9 - _`), **no `=` padding**.
- The relay rejects any `tok` that is not exactly 54 characters of that alphabet.
- **Canonical encoding only (R0.4).** The last character carries 4 unused bits, which must be zero; otherwise the relay answers `malformed`. Go's `base64.RawURLEncoding` and Node's `base64url` both produce canonical output.
- `route` is the exact path segment, which is case-sensitive.
- **Validity:** the relay requires `now < exp <= now + 86400`. Expired tokens and tokens more than 24 h ahead are refused. Allow for clock skew by minting `exp = now + TTL` with TTL well under 24 h, for example the session TTL.
- **Key:** `RELAY_KEY` is the base64url encoding (padding optional) of at least 32 random bytes, for example `node scripts/mint-token.mjs --gen-key`.
  - In production it is a `wrangler secret`. Locally it is passed with `--var RELAY_KEY:…`.
  - If `RELAY_KEY` is unset, or decodes to fewer than 32 bytes, desktops are refused with `503 relay_misconfigured`. The only exception is a local test with `TEST_MODE=1` and `ALLOW_NO_TOKEN=1`.
- **Verification:** WebCrypto `crypto.subtle.verify("HMAC", …)`, which compares in constant time.
- **Privacy:** the Worker removes `tok` from the URL before the room sees it.
- **Issuing:** whoever holds `RELAY_KEY` (the relay operator) mints tokens. In the helper-operated model, the helper's own desktop mints its tokens. The phone never needs the key.

### Worked example (test vector; this key is public and test-only)

| Field | Value |
|---|---|
| `RELAY_KEY` | `AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8` (bytes `00 01 02 … 1f`) |
| `route` | `r03ExampleRoute_abc123XYZ` |
| `exp` | `1798761600` (2027-01-01T00:00:00Z) |
| `msg` | `arr-relay-v1\|r03ExampleRoute_abc123XYZ\|1798761600` |
| `exp_be64` (hex) | `000000006b36ec80` |
| `mac` (hex) | `f31b92dc75c898f34fea70986ae9a80d3ea295e4400ac9475ad696cd316071f1` |
| **`tok`** | **`AAAAAGs27IDzG5LcdciY80_qcJhq6agNPqKV5EAKyUda1pbNMWBx8Q`** |

Three implementations reproduce this vector: `scripts/mint-token.mjs` (node:crypto), `src/token.js` (WebCrypto, which accepts it when `now = exp − 3600`), and an independent Python `hmac` check. The test is `02-token` → "token format: worked example …".

Go sketch for the client, using only the standard library:

```go
func MintRelayToken(key []byte, route string, exp int64) string {
    m := hmac.New(sha256.New, key)
    m.Write([]byte("arr-relay-v1|" + route + "|" + strconv.FormatInt(exp, 10)))
    b := binary.BigEndian.AppendUint64(nil, uint64(exp))
    return base64.RawURLEncoding.EncodeToString(m.Sum(b))
}
// URL: .../v1/data/{route}?role=desktop&tok=<url.QueryEscape(tok)>
```

## Error contract

### HTTP refusals (upgrade not accepted)

Every relay-generated refusal has a JSON body `{"error":"<code>"}`, plus `"retry_after_s": n` and a `Retry-After: n` header when retrying later can help. Under `TEST_MODE=1` an extra `"detail"` field gives the reason (for example `expired`, `bad_mac`, or `requests`). In production `detail` appears only on `bad_request`. Clients must not depend on `detail`.

| HTTP | `error` | Meaning | `retry_after_s` | Client action |
|---|---|---|---|---|
| 503 | `relay_disabled` | `RELAY_ENABLED` is not `"1"` (the default) | – | Relay unavailable. Use P2P or manual signaling. |
| 503 | `relay_misconfigured` | Desktop refused because `RELAY_KEY` is missing or too short (fail closed) | – | Relay unavailable |
| 503 | `quota_exhausted` | Governor daily budget spent (requests, upgrades, rows, or optional bytes) | seconds until 00:00 UTC | Treat as **quota**. Pause the transfer and keep the partial file. |
| 503 | `quota_unavailable` | Governor failed or threw; the relay refuses (fail closed) | 60 | Relay unavailable, retry later |
| 429 | `rate_limited` | Per-client-IP upgrade bucket is empty | seconds until 1 token | Back off `retry_after_s`. Not a budget error. |
| 403 | `bad_token` | Desktop token missing, malformed, wrong MAC, expired, or more than 24 h ahead | – | Mint a fresh token. Do not retry the same one. |
| 410 | `room_expired` | Room lifetime (`MAX_ROOM_SECONDS`) is over | – | Expired (new invite or route) |
| 429 | `room_budget` | Room data byte budget (`MAX_ROOM_BYTES`) is spent | – | Budget |
| 400 | `bad_request` | Bad or missing `role` (`detail: bad_role`) | – | Bug |
| 404 | `bad_request` | Unknown path or malformed route (`detail: not_found`) | – | Bug |
| 426 | `bad_request` | Not a WebSocket upgrade (`detail: websocket_upgrade_required`) | – | Bug |

**Platform errors are not JSON.**

- When Cloudflare's own Free-plan limit is hit, the response comes from the platform, for example HTTP 429 with a body containing `error code: 1027` (documented for Workers).
- Durable Object overage is documented only as "operations may fail with an error". Expect HTTP 5xx or Cloudflare error pages.
- Clients must classify as follows:
  - Any 429 whose body is **not** JSON, or that contains `1027`: quota.
  - Any other non-JSON 5xx, or a failed connection: relay unavailable.
- `TEST_MODE` reproduces the 1027 body through `/test/quota?state=exhausted`.

### WebSocket close codes

| Code | Name | Sent when |
|---|---|---|
| 4002 | `peer_left` | Data peer left or was replaced; data sent with no paired desktop; peer send failed; stale unpaired socket retired |
| 4004 | `expired` | A message arrived after the room lifetime ended. All sockets of the room are closed. |
| 4008 | `byte_budget` | Room data byte budget exceeded (all data sockets), or signaling budget of 1 MiB exceeded (that socket) |
| 4009 | `replaced` | Same role and kind reconnected |
| 4029 | `quota` | **v0.3:** the governor reports exhaustion, or the governor check failed (fail closed), at the next usage report. Data sockets only. In TEST_MODE, also sent by the simulated platform quota (all sockets). |
| 1009 | `too_large` | Message larger than `MAX_MESSAGE_BYTES` (1 MiB) |
| 1000 | normal | Orderly close |
| 1006 | (abnormal) | Transport loss, relay restart, or platform runtime update. Treat as relay unavailable. |

## Changes from R0.2 (backward compatibility)

| Change | Compatible? | Go client impact (`internal/transport/relay.go`; not changed in this task) |
|---|---|---|
| Desktop must send `tok` | **No** for desktops | Add `MintRelayToken` and append `&tok=`. Phones are unchanged. |
| Relay disabled by default (`RELAY_ENABLED`) | Deployment-level | Tests and local runs add `--var RELAY_ENABLED:1` (`relayproc.go` passes `--var` already) |
| Refusal bodies are JSON (previously text) | Statuses for 410 and room 429 unchanged | The existing mapping still works. Add parsing of `error` so that `rate_limited` (429) is not mistaken for `ErrRelayBudget`, and map 503 `quota_exhausted` to `ErrRelayQuota`. |
| `Retry-After` / `retry_after_s` | Additive | Optional: use it for back-off |
| `/healthz` returns JSON (previously `ok\n`) | Status 200 unchanged | `relayproc` only checks the status |
| 4029 now also sent by the real governor | Same code and meaning | None |
| Phone-only rooms never forward | Behavioural tightening | None for honest clients |
| Error `detail` field (TEST_MODE) | Additive | Ignore |
