# Roadmap after the R0.3 prototype gate

The gates are carried over from R0.2. They are owner decisions and were not attempted.

| Gate | Status |
|---|---|
| G1 Physical acceptance (`PHYSICAL_ACCEPTANCE.md`) | Open |
| G2 Cloudflare terms permit the scoped encrypted relay | Open. The official pages returned HTTP 403 here (`relay-worker/docs/TERMS_REVIEW.md`). |
| G3 A free Cloudflare account with no card, created by the relay operator | Open |
| G4 Real-platform quota, memory and error behaviour | Open, after G2 and G3 |

## Next items, in order

| # | Item | Why |
|---|---|---|
| R-1 | Run the physical acceptance procedure; fix what it finds | Converts simulation evidence into physical evidence |
| R-2 | Manual (copy-paste or QR) signaling in the app when no relay is configured | Restores direct connections without any relay; the core already has a pipe signaler |
| R-3 | Enable UDP6 candidates and measure direct success on mobile carriers | Likely raises the direct share on IPv6-capable networks |
| R-4 | Lower minSdk to 29 if R-1 shows no issue | Wider device coverage |
| R-5 | Higher QUIC idle and ICE failed timeouts (for example 30 s) | Survive 20 s blackouts without resuming; app-level resume already covers this |
| R-6 | Per-session lane cap and resource limits on the phone | Bounds a misbehaving approved desktop |
| R-7 | App UI: per-file progress, recovered-file list, accessibility review, translations | Product polish |
| R-8 | Desktop app (GUI) on the Go core; notarised macOS build (needs an Apple developer account, owner decision) | Helper usability |
| R-9 | After G2–G4: helper-operated relay deployment guide with `wrangler secret put RELAY_KEY` | Zero-cost relay per helper |
| R-10 | Re-evaluate iroh if a zero-cost iroh relay becomes available | Best raw performance (TRANSPORT_SELECTION.md) |
| R-11 | Only after all gates: plan Local integration (separate issue, separate review) | Out of scope for R0.3 |
