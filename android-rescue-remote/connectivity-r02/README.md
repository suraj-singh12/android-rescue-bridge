# Android Rescue Remote — R0.2 connectivity prototype

Isolated proof of concept for recovering files from an owner-approved Android phone over the internet. It is not part of Android Rescue Local and not part of the existing ADB-tunnel prototype in `../`. Nothing here is integrated into a shipped application.

**Status:** architecture qualification gate. All network results are simulations (Pion vnet virtual networks, a userspace TCP proxy and the Cloudflare Workers runtime run locally under workerd). There is no physical-device evidence yet. See [Physical validation plan](docs/PHYSICAL_VALIDATION_PLAN.md).

## What it does

```text
 simulated phone (arr-phone)                                   simulated desktop (arr-desktop)
 owner-selected folders, read-only                             helper's machine
        │                                                              │
        │  1. direct: WebRTC data channel (Pion, ICE + free STUN) ─────┤  preferred
        │  2. fallback: WSS :443 → Cloudflare Worker + Durable Object ─┤  opaque, bounded relay
        │                 (also carries the offer/answer exchange)     │
        └──── TLS 1.3, mutually pinned Ed25519 keys, inside every path ┘
              owner approval + 6-digit code, list/get only, resume, SHA-256, no-clobber
```

- The owner starts a time-limited session on the phone, picks folders and shares an invite (`ARR1-…`).
- The desktop connects on the best path, proves the invite secret and waits for the owner's approval. The owner compares a 6-digit code with the helper by voice.
- Files are copied read-only, resumed after interruptions, verified with SHA-256 and saved without overwriting anything.
- The owner can revoke at any time. Live connections close and reconnects get an authenticated refusal.

## Layout

| Path | Contents |
|---|---|
| `cmd/arr-phone`, `cmd/arr-desktop` | Simulated endpoints (CLIs) |
| `cmd/arr-qualify` | Automated qualification suites writing JSONL evidence |
| `internal/secure` | Identities, pinned TLS 1.3 configs, SAS, invite |
| `internal/proto` | Closed read-only protocol (hello, list, get, ping) |
| `internal/phone`, `internal/desktop` | Session, approval, scopes, revocation; resume, verification, no-clobber |
| `internal/transport` | WebRTC path, relay path, path racing, phone listeners |
| `internal/netsim`, `internal/netem` | NAT/CGNAT/firewall simulation (vnet), TCP impairment proxy |
| `relay-worker/` | Cloudflare Worker + SQLite Durable Object relay (`wrangler.toml`, `src/index.js`) |
| `scripts/` | `demo.sh`, `summarize.py` |
| `docs/` | Architecture, comparison, decisions, threat model, test report, plans |

## Quick start

Requirements: Go 1.25+, Node.js 20+, Python 3 (for summaries). No accounts or network services are needed.

```bash
(cd relay-worker && npm ci)      # pins wrangler 4.177.0 / workerd for local runs
go test ./...                    # unit, security and relay integration tests
bash scripts/demo.sh             # single-host demonstration with synthetic data
```

Full qualification and other commands: [REPRODUCE.md](docs/REPRODUCE.md).

## Documents

| Document | Purpose |
|---|---|
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | How the prototype works |
| [ARCHITECTURE_COMPARISON.md](docs/ARCHITECTURE_COMPARISON.md) | Candidates, measurements, recommendation |
| [R01_ROOT_CAUSE.md](docs/R01_ROOT_CAUSE.md) | Why R0.1 WebRTC failed 6/6, differential diagnosis |
| [CLOUDFLARE_RELAY.md](docs/CLOUDFLARE_RELAY.md) | Free-plan limits, quota arithmetic, failure behaviour, terms risk |
| [SUPPORTED_NETWORKS.md](docs/SUPPORTED_NETWORKS.md) | Supported conditions and fallback ladder |
| [THREAT_MODEL.md](docs/THREAT_MODEL.md) | Updated threat model |
| [DECISIONS.md](docs/DECISIONS.md) | Decision records |
| [TEST_REPORT.md](docs/TEST_REPORT.md) | Methodology, results, limitations |
| [PHYSICAL_VALIDATION_PLAN.md](docs/PHYSICAL_VALIDATION_PLAN.md) | Remaining device and deployment validation |
| [REPRODUCE.md](docs/REPRODUCE.md) | Setup and test commands |
