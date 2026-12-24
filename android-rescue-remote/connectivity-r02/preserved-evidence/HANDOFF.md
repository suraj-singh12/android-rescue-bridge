# Agent handoff — Android Rescue Remote R0.2

## State

R0.2 has stopped at the **connectivity prototype and architecture qualification gate**. The architecture is qualified **in simulation only**. Nothing is deployed, pushed, merged or integrated into an application. Android Rescue Local and the ADB-tunnel Rescue Bridge are unchanged.

- Baseline: `origin/dev` = `7209f44f5d311475224cb8ee5754e470293ce02b`. `main` at `29bd131` has the same tree, a merge of #77.
- Patch: `integration/0001-Remote-add-isolated-R0.2-connectivity-qualification-.patch`. One commit, 50 files, all under `android-rescue-remote/connectivity-r02/`. Zero changes elsewhere, verified with `git diff --name-only`.
- The patch was verified on a fresh checkout of dev:
  - `git am` applies;
  - `go vet` and `go test` pass;
  - Local's unittest suite passes (110 tests);
  - the remote CI checks (`py_compile`, `bash -n`) pass.
  - Log: `evidence/integration-verify.log`.

## Inputs not available

The R0 and R0.1 feasibility packages were **not** in the workspace (repository, branches, issues or session files). R0.1's 6/6 failure was therefore diagnosed by differential reproduction, not from its logs (`prototype/docs/R01_ROOT_CAUSE.md`). If those packages exist, check them against the four-step classification there first. The brief's settled constraints (separate from Local, explicit approval, read-only, no remote ADB or shell, zero cost) were treated as binding.

## Recommendation (evidence-based, gated)

Direct WebRTC (Pion) raced against an opaque, bounded WSS relay on **Cloudflare Workers Free + SQLite Durable Objects**, which also carries signaling. The **same** E2E layer runs on every path: TLS 1.3 with mutually pinned Ed25519 keys, owner approval bound to a session SAS, and a closed read-only protocol with resume, SHA-256 and no-clobber. Fallbacks: manual copy-paste signaling, then pause and resume, then Android Rescue Local.

| Gate | Status |
|---|---|
| G1 physical devices | Open. See `prototype/docs/PHYSICAL_VALIDATION_PLAN.md` |
| G2 Cloudflare terms (proxy-services and large-file clauses) | **Open, owner/legal.** No clause found that explicitly permits or prohibits this use. |
| G3 free account, no card | Open, owner. Not created by design. |
| G4 real-platform memory, quota and error behaviour | Open |

R0.3 candidate: iroh as the direct engine. It measured about 5× throughput, lower memory and has a maintained Android AAR. It is blocked on a zero-cost relay, because n0 public relays are for development and hobby use only.

## Key numbers (simulation, synthetic data)

- **NAT matrix (360 sessions, 100% as predicted by RFC 4787):**
  - STUN only: 42%;
  - STUN + TURN/UDP: 70%;
  - **direct + relay: 100%** (51 direct, 69 relay).
- **Connect time:** median 631 ms direct; 1,518 ms relayed, bounded by the 1.5 s grace.
- **1 GiB with a 40% interruption:** direct 80 MiB/s (resume 13.5 ms); relay 176–201 MiB/s on local workerd (resume 33 ms). SHA-256 verified in every case.
- **CPU:** Pion costs about 30 s per GiB per endpoint; the relay path about 3–5.5 s per GiB. This needs measuring on a phone.
- **Direct path under impairment:**
  - RTT 300 ms: 2.2 MiB/s;
  - 1% loss: 0.38 MiB/s;
  - the relay handled latency better. Consider goodput-aware path choice (D-22).
- **Recovery after faults:**
  - blackout 15 s: resumed 1.4 s after restore;
  - Wi-Fi to carrier symmetric NAT: P2P to relay in 7.5 s (timeout-bound; D-21 would fix this);
  - relay cut: 0.1 s;
  - quota reset: resume in 3.9 s;
  - relay process restart: resume in 3.5 s.
- **Security:**
  - relay tap showed no plaintext;
  - impostor phone rejected 3/3 with 0 prompts;
  - revocation in 55–94 ms;
  - scope escapes and 9 write/exec/ADB ops refused.
- **Relay capacity per account:** conservatively about 19.5 GiB/day; about 390 GiB/day if the 20:1 ratio applies to enforcement.

## Where things are

| Path in the archive | Contents |
|---|---|
| `prototype/` | The patch content (Go module + worker + docs). Start with `README.md`, then `docs/`. |
| `evidence/qualification/` | Final run: JSONL per suite, `SUMMARY.md`, console and relay logs, Go test logs |
| `evidence/quick-smoke-final/` | Quick all-suites run on the final code (5.5 min, all as expected) |
| `evidence/bench-iroh/`, `evidence/bench-libdatachannel/` | Candidate benchmarks (loopback) |
| `evidence/relay-window-*` | Window and message-size experiments |
| `evidence/android-build/` | android/arm64 cross-compile log and binary hash (not executed) |
| `evidence/demo/` | `scripts/demo.sh` transcript |
| `bench/` | iroh and libdatachannel benchmark sources |
| `research/` | Licence, maintenance, terms and quota research with sources |
| `integration/` | Baseline, patch, checksums, apply instructions |

## Defects found and fixed (do not regress)

1. Durable Object `webSocketMessage` must not `await` before forwarding, or it reorders the stream.
2. Relay data sockets are single-use and paired by ID. Without that, a reconnect paired with a stale socket (about 14 s outage).
3. Relay writes must be coalesced. One message per TLS record gave about 9× lower throughput and about 16× more billed messages.
4. Flow control must cap each message to the free window and advertise the window. Otherwise it deadlocks with small or mismatched windows.
5. After revocation the phone must keep answering with an authenticated `revoked` for a short time. The in-band notice can be stuck behind flow control.

## Next steps, in order

1. The owner decides G2 and G3. If the relay is not permitted, the supported set shrinks to the "direct" cells in `SUPPORTED_NETWORKS.md`, plus manual signaling and Local.
2. Phase P1 on a real Workers deployment: memory, quota counters, the real 1027 and Durable Object errors. Tune `ARR_RELAY_MSG_KIB` and `ARR_RELAY_WINDOW_KIB`.
3. Android harness app around the Go core: SAF, foreground service, approval screen with the SAS, ConnectivityManager-triggered reconnect (D-21), UDP6 (D-20). Then run the device phases P2–P4.
4. Run the R0.3 iroh experiment: iroh direct with our signaling and the Durable Object relay fallback.
5. Optional: a CI job for this module (`go vet`, `go test`; relay tests skip without `npm ci`).

## Environment notes for the next agent

- **Sandbox limits:**
  - This sandbox has **no outbound UDP**, which the doctor suite shows.
  - It has no network namespaces, tc or iptables.
  - Background processes do not survive between shell calls, so run relay-dependent steps in one command; `relayproc` handles this for tests.
- **wrangler needs a writable `XDG_CONFIG_HOME`.** `relayproc` and `demo.sh` set it. Give each concurrent `wrangler dev` its own `--name`, or the local dev registry cross-routes Durable Objects.
- **Android builds:** `GOOS=android GOARCH=arm64 CGO_ENABLED=0` needs `-ldflags=-checklinkname=0` (because of `wlynxg/anet`).
- **Relay route IDs** must match `[A-Za-z0-9_-]{22,64}`.
- **Boundaries kept:** no accounts, no deployments, no pushes or PRs, no paid services, synthetic data only, Local untouched.
