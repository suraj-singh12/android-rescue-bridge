# Relay v0.3: hardened bounded relay (Cloudflare Worker + SQLite Durable Objects)

Status: **local qualification only. Deployment is disabled** (see [TERMS_REVIEW.md](TERMS_REVIEW.md)). Nothing in this directory has been deployed, and no Cloudflare account was used. All results below come from `wrangler dev --local`, which runs workerd. Versions are recorded in `evidence/environment.json`: wrangler 4.177.0, miniflare 5.20261217.1, workerd 1.20261217.1, Node v24.24.0.

Base: R0.2 `proto/relay-worker` (copied, R0.2 untouched). The wire contract is in [RELAY_PROTOCOL.md](RELAY_PROTOCOL.md).

## Design

```
client ──WS upgrade──► Worker (fetch)
                        1. /healthz                     (always answers)
                        2. RELAY_ENABLED == "1" ?       else 503 relay_disabled
                        3. route / upgrade / role       else 404 / 426 / 400 bad_request
                        4. desktop: verify tok (HMAC)   else 403 bad_token (503 relay_misconfigured if no key)
                        5. [TEST_MODE] simulated platform quota → 429 "error code: 1027"
                        6. isolate deny caches          (no DO request for known refusals)
                        7. GOVERNOR.admit(ipKey)        → 503 quota_exhausted / quota_unavailable, 429 rate_limited
                        8. ROOMS[route].fetch           (x-arr-admit header set by the Worker, tok removed)
RelayRoom (one DO per route, hibernating WebSockets)
   webSocketMessage: SYNCHRONOUS. forward first, then account(); usage is
   prepaid to GOVERNOR.report() in batches (fire-and-forget); not ok → close data sockets 4029
QuotaGovernor (one DO, "global"): day counters (1 SQLite row) + in-memory per-IP token buckets
QuotaSim (TEST_MODE only): emulates the platform's own exhaustion (R0.2 behaviour, kept)
```

### Ordering invariant

`webSocketMessage` never awaits. It forwards the message, then calls `account()`, which may start a `GOVERNOR.report()` promise without awaiting it. That is the same pattern as R0.2's TEST_MODE quota check.

Test `03-relay` "ordered binary forwarding" sends 32 MiB as 128 × 256 KiB messages through a 4 MiB credit window with an ack per 1 MiB. Every chunk carries its index. Result: 0 out-of-order messages, and SHA-256 identical on both ends (`a9f56fa7…62edc`).

### What changed from R0.2 and why

| # | Change | Reason |
|---|---|---|
| 1 | `RELAY_ENABLED` guard (default `"0"`): every path except `/healthz` returns 503 `relay_disabled`; `/healthz` reports `enabled`. `workers_dev=false`, `preview_urls=false`, no routes, no deploy script. `scripts/check-deploy-disabled.mjs` enforces this and runs at the start of `npm test`. | Fail closed if someone deploys by accident |
| 2 | Desktop admission token (HMAC-SHA256 over route and expiry, ≤ 24 h). Phones need no token, but a room only pairs and forwards with a token-admitted desktop. | Strangers cannot use the relay as a free generic pipe. A stranger can open phone sockets, but nothing is ever forwarded to or from them. |
| 3 | `QuotaGovernor` DO plus room usage batches | Stop work before the platform's daily Free limits |
| 4 | Per-IP token bucket inside the governor | Bound upgrade floods per client |
| 5 | JSON error bodies, `Retry-After`, new codes | One uniform client contract |
| 6 | Rooms write SQLite rows only after a token-admitted desktop joined. Creation time is otherwise kept in socket attachments. Storage moved to the synchronous `ctx.storage.kv` API. | Strangers cannot cause row writes, and there are no awaits in handlers |
| 7 | `/test/clock`, `/test/fault`, `/test/state` (TEST_MODE only) | Rollover and fault-injection tests |

Kept unchanged: per-room byte budget (4008, then 429 `room_budget`), lifetime (4004, then 410 `room_expired`), message cap (1009), signaling budget 1 MiB (4008), single-use data pairing, one socket per role and kind (4009/4002), hibernation API, `ping`→`pong` auto-response, and the TEST_MODE `/test/quota` simulation.

## Configuration

Values are set in `[vars]` of `wrangler.toml`. `RELAY_KEY` is a secret and never a var. The deploy guard fails if it appears in `[vars]`.

| Var | Default | Meaning |
|---|---|---|
| `RELAY_ENABLED` | `"0"` | Only `"1"` enables the relay |
| `RELAY_KEY` | unset (secret) | base64url of ≥ 32 random bytes; HMAC key for desktop tokens |
| `TEST_MODE` | `"0"` | Enables `/test/*`, `X-Test-Client-IP`, error `detail`, QuotaSim |
| `ALLOW_NO_TOKEN` | `"0"` | Only with `TEST_MODE="1"` and no `RELAY_KEY`: admits desktops without a token |
| `MAX_ROOM_BYTES` | 4294967296 | Data bytes per room lifetime |
| `MAX_ROOM_SECONDS` | 3600 | Room lifetime |
| `MAX_MESSAGE_BYTES` | 1048576 | Max received message |
| `DAILY_REQUEST_BUDGET` | 80000 | Estimated DO requests per UTC day (Free: 100,000) |
| `DAILY_UPGRADE_BUDGET` | 80000 | Admitted upgrades per UTC day. Each one is a Worker request (Free: 100,000). |
| `DAILY_ROWS_BUDGET` | 80000 | SQLite rows written per UTC day (Free: 100,000) |
| `DAILY_BYTES_BUDGET` | 0 (off) | Optional cap on bytes received by rooms |
| `INCOMING_MSG_RATIO` | 1 | Incoming WS messages per counted DO request. The platform bills 20:1, but enforcement may count 1:1 (community reports), so 1 is the conservative choice. |
| `REPORT_FIRST_MSGS` / `REPORT_EVERY_MSGS` / `REPORT_EVERY_BYTES` | 16 / 1000 / 64 MiB | Room usage batch: starts at 16 messages (1 MiB), doubles each batch, capped at 1000 messages or 64 MiB |
| `QUOTA_PERSIST_EVERY` / `QUOTA_PERSIST_REQUESTS` / `QUOTA_FLUSH_MS` | 25 / 100 / 30000 | Governor writes its row after 25 unsaved calls or 100 unsaved requests. Smaller changes are flushed by one alarm 30 s later. |
| `RATE_LIMIT_PER_MIN` / `RATE_LIMIT_BURST` / `RATE_LIMIT_MAX_KEYS` | 30 / 10 / 10000 | Per-IP upgrade token bucket and the bound on its table size |

## Quota governor

**Day key:** `YYYY-MM-DD` in UTC, using the governor's clock: `Date.now()`, plus a TEST_MODE offset from `/test/clock`. Every call compares the stored day with the current one. A new day resets all counters and writes the row immediately.

**What is counted** (estimated DO requests):

| Event | Requests counted |
|---|---|
| `admit()` RPC (every upgrade that passes token checks, including refused ones) | 1 |
| Room fetch after a successful admit | 1 |
| `report()` RPC | 1 |
| Incoming WS messages in rooms (every message, also dropped ones) | 1 / `INCOMING_MSG_RATIO` each |
| Governor alarm invocation | 1 |

**Room batches (prepay).** On the first message after the prepaid allowance runs out, a room charges `used − paid + batch` messages, and the matching bytes, in one `report()`. It then keeps forwarding without waiting.

- Batches double from 16 up to 1000 messages, or 1 MiB up to 64 MiB.
- When the last socket closes, the room refunds the unused prepaid part. Refunds count only toward the day they were charged on.
- Because usage is prepaid, a room that hibernates or is evicted can only make the governor **over-count** (by at most one batch). It cannot under-count.
- Starting small keeps a signaling-only room's charge in the tens of requests: test `03-relay` signaling measured 22.

**Exhaustion.**

- `admit()` refuses if one more request would exceed `DAILY_REQUEST_BUDGET`, or if `DAILY_UPGRADE_BUDGET`, `DAILY_ROWS_BUDGET` or the optional bytes budget is spent. The response is 503 `quota_exhausted` with `retry_after_s`, which equals the `Retry-After` header and gives the seconds until 00:00 UTC.
- `report()` returns `ok:false` once the request, rows or bytes budget is spent. The room then closes its **data** sockets with 4029.
- The upgrade budget does not stop active sockets, because active sockets cost no Worker requests.
- Signaling sockets stay open. Their traffic is bounded by the 1 MiB signaling budget and the room lifetime. Keeping them open keeps P2P negotiation possible.

**Fail closed.** Any exception while hashing the IP or calling `admit()`, and any malformed verdict, returns 503 `quota_unavailable` (Retry-After 60). Any rejected or failed `report()` closes data sockets with 4029. Test `06-fault` injects a throwing governor.

**Isolate caches.** The Worker caches `rate_limited` refusals per IP key (≤ 4096 entries) and the `quota_exhausted` deadline for the current isolate. Repeated refusals therefore cost no DO request. Under TEST_MODE, `/test/clock` and `/test/fault` clear these caches.

**SQLite writes.** The governor's state is one row. It is written after 25 unsaved calls or 100 unsaved requests, or by one alarm 30 s after a smaller change. The alarm costs one row and one request.

- Worst case with continuous trickle traffic: about 2,880 alarms/day (5,760 rows) plus count-triggered writes, at most `calls / 25`, so about 3,200/day at the 80k budget.
- Rooms: 1 row when the first token-admitted desktop joins, 1 per 64 MiB, and 1–2 at close.
- Phone-only rooms write nothing.
- Test `08-persist`: counters survive a process kill and restart.

## Quota arithmetic per relayed GiB

Assumes 256 KiB data messages and an ack every 1 MiB, the Go client defaults.

| Item | Per GiB |
|---|---|
| Phone → relay data messages | 4,096 |
| Desktop → relay acks | 1,024 |
| Incoming messages total | **5,120** |
| Governor `report()` calls (steady state, bytes trigger at 62.5 MiB) | ≈ 16.4 |
| Per session overhead (4 upgrades × 2, batch ramp-up ≈ 6 reports, close refund 1) | ≈ 15, once |
| SQLite rows | ≈ 16 (room bytes) + ≈ 3 per session + governor writes |

| Budget (defaults) | `INCOMING_MSG_RATIO=1` (conservative, governs) | If the platform applies 20:1 |
|---|---|---|
| Governor-estimated DO requests per GiB | 5,120 + 16 ≈ **5,137** | 256 + 16 ≈ 272 |
| GiB/day within `DAILY_REQUEST_BUDGET` = 80,000 | **≈ 15.5 GiB/day** | ≈ 290 GiB/day (set ratio 20 only after the real enforcement ratio is measured) |
| Sessions/day within `DAILY_UPGRADE_BUDGET` (4 upgrades/session) | 20,000 | 20,000 |
| DO duration (13,000 GB-s/day, not governed) | ≈ 13 GB-s/GiB at 10 MiB/s → ≈ 990 GiB/day; ≈ 200 GiB/day at 2 MiB/s | same |

R0.2 planned ≈ 19.5 GiB/day against the raw 100k limit. v0.3 stops at 80 %, about 15.5 GiB/day. The remaining 20 % absorbs requests the governor cannot see:

- Worker requests that are refused before admission (404, 403, `/healthz`). These cost Worker requests but no DO requests.
- App-level `ping` auto-responses. Their request accounting is not documented. Protocol pings are free.
- Up to one batch of under-count from the governor's own unsaved state if it is evicted before the alarm fires.

The platform's own 1027 or DO errors remain the final backstop, and clients classify them as quota.

## Rate limiting: design choice

- **Where it runs:** an in-memory token bucket inside the `QuotaGovernor` DO, keyed by `HMAC-SHA256(RELAY_KEY, "arr-rl-v1|" + ip)` truncated to 128 bits, or plain SHA-256 if there is no key. The Worker computes the key. Raw IPs never reach the DO, are never stored, and are never logged.
- **Default:** 30 upgrades per minute per IP, burst 10. 429 `rate_limited` carries `Retry-After` = seconds until one token is available.
- **IP source:** the `CF-Connecting-IP` header. In TEST_MODE, `X-Test-Client-IP` overrides it. A missing header maps to one shared bucket (stricter).
- **Memory bound:** `RATE_LIMIT_MAX_KEYS` (10,000) entries. When full, buckets that have fully refilled are dropped first (they carry no state), then the least recently used.
- **Why in the governor and not a separate IP-sharded DO:** every upgrade already makes exactly one `admit()` call to the governor. Checking the bucket in that call costs **zero extra DO requests** and gives one strict, consistent limit. A sharded limiter would add a DO request per upgrade, about 1.25 % of the request budget at 80k upgrades. The cost of this choice is one global object on the admission path. Its soft limit is 1,000 requests/s per object, against an average of about 1 upgrade/s at the daily budget.
- **Why not the Workers Rate Limiting binding** (`ratelimits` in wrangler config): per the official docs source (see TERMS_REVIEW.md §2), it is supported locally. However:
  - It is approximate and per Cloudflare location: "Requests can exceed your configured limit".
  - Its period must be 10 or 60 s, and it returns no retry time.
  - The docs say: "If you need one strict limit across all locations, implement a rate limiter with Durable Objects."
  - **Whether it is available on Workers Free is not stated** in the docs (UNVERIFIED).
  - It is therefore not used. Nothing in the local tests depends on it.
- **Limits of the design:**
  - Buckets reset when the governor is evicted (after idle). The bucket state lost that way is always "nearly full".
  - Many-IP attackers are bounded by the daily budgets, not by this limiter. They can exhaust the relay for the day (fail closed: a denial of service, never an open pipe).
  - Rate-limited attempts still cost one DO request, unless the isolate deny cache answers them.

**Simultaneously open rooms** cannot be capped cheaply across DOs. That would need a global counter touched on every room open and close, plus correct accounting under eviction. Instead, v0.3 bounds:

- upgrades per IP (rate limit) and per day (`DAILY_UPGRADE_BUDGET`);
- bytes and lifetime per room;
- forwarding to token-admitted desktops only.

Hibernated idle rooms cost no duration.

## Fail-closed matrix

| Condition | Result |
|---|---|
| `RELAY_ENABLED` missing or not `"1"` | All paths except `/healthz` → 503 `relay_disabled`. `/healthz` → `{"enabled":false}`. TEST_MODE does not bypass this. |
| wrangler.toml enables relay, workers_dev, preview_urls, routes, custom domains, TEST_MODE, or puts RELAY_KEY in vars; deploy-like npm script | `check-deploy-disabled.mjs` exits 1, and `npm test` aborts |
| `RELAY_KEY` missing or shorter than 32 bytes | Desktops → 503 `relay_misconfigured`. Phones are admitted but never paired, so nothing is forwarded. Bypass only with `TEST_MODE=1` and `ALLOW_NO_TOKEN=1`. |
| Token missing, malformed, wrong MAC, expired, or more than 24 h ahead | 403 `bad_token` |
| Desktop reaching a room without the Worker's admit header | 403 `bad_token` (defense in depth; rooms are reachable only through the Worker, so this is not externally testable) |
| Governor throws, is unreachable, or returns a malformed verdict | 503 `quota_unavailable`. Active data sockets → 4029 at the next report. |
| Budget spent | 503 `quota_exhausted` + Retry-After to 00:00 UTC. Data sockets → 4029 at the next report. |
| IP hashing fails | 503 `quota_unavailable` |
| Bucket empty | 429 `rate_limited` + Retry-After |
| Room hibernates or is evicted with a prepaid batch | Over-count only (safe) |
| Governor evicted with unsaved changes | Under-count of < 25 calls or < 100 requests; normally prevented by the 30 s flush alarm |
| Platform limit (1027, DO errors) | Platform refuses; clients treat it as quota or unavailable |

## Not governed / residual risks

- **DO duration (GB-s)** is not metered by the governor. Hibernation keeps idle rooms free. At the budgets above, the request budget binds long before duration (≈ 990 GiB/day at 10 MiB/s).
- **Worker requests that never reach the governor** (bad tokens, 404, `/healthz`) are not counted. A flood of them hits the platform's 1027 limit, which is the platform failing closed.
- **Phone role is unauthenticated** by design. Strangers can open phone sockets and cost admit requests, bounded by the rate limit and the daily budget. They get nothing forwarded and cause no SQLite writes.
- The local runtime is not the platform. Throughput is loopback and memory is dev-runtime. Real enforcement ratios and real error bodies were not observed.
- **Test-client artefact:** Node's WebSocket client (undici) fires `close` only when the TCP connection ends. For sockets that the relay closes from a different event than their own message (replace 4009, budget 4008, quota 4029), the local runtime takes about 10 s to end TCP. The close codes are correct. Clients that act on the close frame, such as Go's `coder/websocket`, are not affected. This was observed, not investigated further.

## Local qualification

Run from this directory. No account, login, or deployment is involved.

```bash
source ~/.nvm/nvm.sh
npm ci
npm run guard      # static deploy guard (exit 1 if anything could expose the relay)
npm test           # guard + 8 node:test suites; each spawns/stops its own workerd
```

`npm test` writes:

- `evidence/results.jsonl`: one line per test (`suite`, `name`, `ok`, `duration_ms`, `details`)
- `evidence/test-console.log`: full console output
- `evidence/environment.json`: tool versions

Each suite starts `wrangler dev --local --ip 127.0.0.1 --port <free> --inspector-port 0 --persist-to <tmpdir> --name arr-relay-r03-<suite>-<port>` with the needed `--var` flags. The environment sets `WRANGLER_SEND_METRICS=false DO_NOT_TRACK=1 CI=1 XDG_CONFIG_HOME=$PWD/.wrangler-home CLOUDFLARE_CF_FETCH_ENABLED=false`. The last one stops wrangler from fetching `workers.cloudflare.com/cf.json`.

| Suite | Covers |
|---|---|
| `01-guard` | Disabled relay (503 everywhere, healthz `enabled:false`); deploy guard passes on repo; fails on 13 mutations |
| `02-token` | Worked example vector; valid, wrong key, wrong route, expired, too-far-future, missing, malformed (6 variants); missing-key fail-closed (two instances); phone-only room never forwards; token desktop forwards |
| `03-relay` | 32 MiB ordered transfer with SHA-256; 1009; 4009/4002; signaling, ping/pong, peer_left; 404/426/400 JSON |
| `04-limits` | Byte budget 4008 → 429 `room_budget`; lifetime 4004 → 410 `room_expired` |
| `05-quota` | Request budget 50 → data sockets 4029, 503 `quota_exhausted` with Retry-After to UTC midnight; rollover via `/test/clock`; upgrade budget |
| `06-fault` | Throwing governor → 503 `quota_unavailable`, data sockets 4029, recovery; simulated platform 1027 + 4029 |
| `07-ratelimit` | Default bucket: 10 × 101 then 429 (Retry-After 2), other IP unaffected, recovery after refill; bounded table, no raw IPs in state or logs |
| `08-persist` | Governor counters survive a process kill and restart (alarm flush) |
