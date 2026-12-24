# Cloudflare Workers Free + Durable Objects as a bounded relay

Facts were verified on 2026-12-23 from the Cloudflare docs source repository (`cloudflare/cloudflare-docs`, branch `production`). developers.cloudflare.com itself returned HTTP 403 to this environment. Full citations: `research/cloudflare.md` and `research/SOURCES.md` in the delivery package. No account was created and nothing was deployed. All relay behaviour below was exercised under the local workerd runtime (`wrangler dev --local`, wrangler 4.177.0, workerd 1.20261217.1).

## Availability

- Durable Objects are available on Workers Free, **SQLite-backed only**. The worker uses `new_sqlite_classes`.
- The WebSocket Hibernation API shows no paid-plan restriction. There is no explicit statement either way (UNVERIFIED).
- **Whether Workers Free needs a payment method is not stated in the docs.** A community post says it does not (UNVERIFIED). Deployment needs a Cloudflare account, which only the owner may create.

## Free-plan limits that matter

| Limit | Free value |
|---|---|
| Worker requests | 100,000/day (each WebSocket upgrade counts once; messages through a Worker do not) |
| DO requests | 100,000/day, including incoming WebSocket messages. Billing counts incoming messages at 20:1; outgoing messages and protocol pings are free. |
| DO duration | 13,000 GB-s/day at 128 MB per object, about 28 object-hours/day. Hibernated or idle objects accrue none. |
| SQLite | 5 M rows read/day, 100 k rows written/day, 5 GB per account |
| WebSocket message | 32 MiB received max (this relay caps at 1 MiB) |
| Memory | 128 MB per isolate |
| Reset | 00:00 UTC daily |

## Behaviour when limits are exceeded

- **Workers:** Error 1027 ("Worker exceeded free tier daily request limit"), until reset.
- **Durable Objects:** "further operations … may fail with an error". There is no documented status code or message, and nothing on whether open WebSockets are closed. Community reports describe enforcement that does not apply the 20:1 ratio, and blocks that persisted past reset (UNVERIFIED).
- **Client design:** every relay failure is classified and treated as "relay unavailable". The transfer pauses with the partial file kept, P2P and manual signaling remain available, and the transfer resumes when the relay returns.
  - Recognised failures: HTTP 429 with `1027`, HTTP 429 or 410 from the room, close codes 4002/4004/4008/4009/4029, refused or failed connections.
  - Verified in simulation: `quota-exhausted-at-start` reports `relay-quota`. In `quota-exhausted-mid-transfer-then-reset`, the transfer resumed 3.9 s after reset with SHA-256 intact.

## Quota arithmetic per relayed GiB

These figures assume the defaults: 256 KiB data messages and an acknowledgement every 1 MiB (a quarter of the 4 MiB window).

| Item | Incoming DO messages per GiB |
|---|---|
| Phone → relay data | 4,096 |
| Desktop → relay acknowledgements | 1,024 |
| Pings and requests | tens |
| **Total** | **≈ 5,120** |

| Constraint | If 20:1 applies to enforcement | If it does not (community report) |
|---|---|---|
| DO requests (100 k/day) | ≈ 256 requests/GiB → **≈ 390 GiB/day** | **≈ 19.5 GiB/day** |
| DO duration (13,000 GB-s/day) | ≈ 990 GiB/day at 10 MiB/s; ≈ 200 GiB/day at 2 MiB/s | same |

Plan with the conservative figure of **≈ 19.5 GiB/day per account**, shared by every relayed session on that account. P2P sessions use the relay only for signaling: a few kilobytes and four upgrade requests.

Relayed messages could be raised to 1 MiB, which is the relay's cap; the platform allows 32 MiB. Acknowledgements could be sent less often with a larger window. Either change would roughly double or triple the conservative capacity, but only after memory has been measured on the real platform. Use `ARR_RELAY_MSG_KIB` and `ARR_RELAY_WINDOW_KIB` for those experiments.

## Terms of service risk (owner/legal gate)

- No clause found either permits or prohibits relaying end-to-end encrypted file bytes through Workers or Durable Objects.
- Two clauses create risk:
  1. **Proxy services:** the Self-Serve Subscription Agreement (reportedly §2.2.1(j)) restricts using the services "to provide a virtual private network or other similar proxy services". A scoped relay between two owner-paired endpoints is not a general VPN or proxy. That is an interpretation, not Cloudflare's statement.
  2. **Large files:** the CDN clause in the Service-Specific Terms says large files need "Paid Services (e.g., the Developer Platform…)". Whether this applies to Worker or DO relaying is ambiguous.
- Revised agreements take effect on 2027-01-15.
- Section numbers and exact wording were not checked against the live pages, which returned 403.
- **Gate G2:** do not deploy until the owner has legal confirmation or written confirmation from Cloudflare.

## Bounding and abuse resistance in the worker

- The room ID is a 128-bit capability derived from the invite secret. The relay cannot derive the secret or read content.
- **Per room:** 1 MiB message cap, 4 GiB data budget (configurable), 1 h lifetime, 1 MiB signaling budget, one socket per role and kind, single-use pairing.
- **Durable Object writes:** only two rows per room, plus one row per 64 MiB.
- **Not yet bounded:** per-IP or per-account rate limiting across rooms. Someone who learns a route can disrupt that room by replacing sockets, but cannot authenticate or read (`impostor-phone-on-route`: 3/3 pin rejections, 0 prompts, 0 bytes). A global limiter would need another Durable Object and costs requests. It is deferred until a deployment exists.

## Local simulation versus the platform

| Exercised locally | Not representative |
|---|---|
| Routing, pairing, hibernation API calls, close codes, ordering, budgets, simulated quota (`TEST_MODE=1` only), outages (process kill), flow control | Throughput: about 200 MiB/s on loopback. Memory: workerd RSS grew from 245 MiB to 650 MiB under load. That is local dev-runtime garbage and is unchanged with 512 KiB windows (`evidence/relay-window-*`), not the 128 MB isolate. Real quota enforcement, real 1027 responses, edge location and latency. |

## Ordering hazard found and fixed

The first relay version awaited a quota lookup inside `webSocketMessage`. The Durable Object then processed the next message before forwarding the current one. That reordered TLS records, and the TLS layer detected it ("bad record MAC") before any file data was affected. The handler is now synchronous: it forwards first and runs any asynchronous checks after. Durable Object input gates do not protect ordering across `await` points that are not storage operations.

## Deployment models (for the owner to choose later)

| Model | Pros | Cons |
|---|---|---|
| Helper-operated: each helper deploys the worker to their own free account. The invite carries any relay URL. | Quota and terms exposure isolated per helper. No project infrastructure. | Each helper needs a Cloudflare account. |
| Project-operated shared relay | Zero setup for helpers | All users share about 19.5 GiB/day (conservative). The project carries the terms risk. |
