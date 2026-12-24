# Android Rescue Remote — R0.2 delivery

Automated connectivity qualification and an isolated, working proof of concept for Android Rescue over the internet, with a strictly zero-cost infrastructure budget.

> **Evidence class: simulation.** Endpoints are simulated (Go processes), networks are Pion vnet models plus a userspace TCP proxy, and the Cloudflare relay runs locally under workerd. No physical device, emulator, real carrier network or Cloudflare deployment was used. No accounts were created.

## Verdict at the qualification gate

| Question | Answer |
|---|---|
| Why did R0.1 WebRTC fail 6/6? | The R0.1 package was not available here, so each cause class was reproduced instead. The 6/6 pattern is produced deterministically by a **runtime restriction**: no outbound UDP, as proven in this agent environment, combined with a **STUN-only configuration**. Symmetric or carrier NAT without a relay, and two signaling defects, also produce it. See `prototype/docs/R01_ROOT_CAUSE.md`. |
| Best qualified architecture | Direct WebRTC (Pion) raced against an opaque, bounded **WSS relay on Cloudflare Workers Free + Durable Objects**. The same pinned TLS 1.3, owner-approval and read-only layer runs on every path. 100% of 120 simulated network sessions, against 42% for R0.1-style STUN-only. |
| Is universal zero-cost connectivity possible? | No. It holds only while the relay is permitted, within quota, and TCP/443 is reachable. Supported conditions and the fallback ladder are in `prototype/docs/SUPPORTED_NETWORKS.md`. |
| Open gates | G1 physical devices · **G2 Cloudflare terms (owner/legal)** · G3 owner creates a free account (no card) · G4 real-platform limits |

## Contents

| Path | What |
|---|---|
| `HANDOFF.md` | Concise agent handoff: state, numbers, defects, next steps |
| `prototype/` | Complete source: Go module, Cloudflare Worker, scripts, tests, docs. Identical to the patch content. |
| `prototype/docs/` | Architecture, comparison and recommendation, R0.1 diagnosis, Cloudflare relay, supported networks, threat model, decisions, test report, physical validation plan, reproduction |
| `evidence/` | Raw JSONL, logs, summaries, benchmarks, demo transcript, integration verification |
| `bench/` | iroh and libdatachannel benchmark sources |
| `research/` | Licensing, maintenance, terms and quota research with sources (accessed 2026-12-23) |
| `integration/` | Exact baseline commit, patch for Codex, checksums, apply instructions |

## Start here

1. `HANDOFF.md`
2. `prototype/docs/ARCHITECTURE_COMPARISON.md`
3. `evidence/qualification/SUMMARY.md`
4. `prototype/docs/REPRODUCE.md`. To try it: `cd prototype && (cd relay-worker && npm ci) && bash scripts/demo.sh`
