# Handoff — Android Rescue Remote R0.4 (delivery copy)

Local commit `421c863dad1e8ebc72d455454041ee0a77f89290` (tree `cfafc9f3d81cc121f52a01134fd6f38590935e6f`) on `experimental/rescue-remote`, parent `06f1faa`. Not pushed. The in-repository copy is `android-rescue-remote/companion-r03/docs/HANDOFF_R04.md`.


## State

R0.4 stopped at the **physical acceptance gate (G1)**. Physical validation is **pending**: nothing has run on a phone or a Mac.

- Nothing was pushed, merged, published or deployed. No account was created and nothing was spent (₹0).
- The R0.4 commit exists only on the local branch `experimental/rescue-remote`, on top of `06f1faa737317ff715f1564625891bccaf4d734c`. The delivery carries it as `0001-*.patch`.
- **Evidence class:** source review, host tests, host builds and a host simulation of the acceptance sessions.

## What changed

All changes are inside `android-rescue-remote/companion-r03/`, plus the remote programme records (`../../docs/feasibility/PRESERVATION.md` and the repository tracker). Android Rescue Local and R0.2 are untouched.

| Area | Change | Finding |
|---|---|---|
| Desktop client | The helper sees the code before the owner decides. Scope names are confined to one path component. A transfer must reach its announced size. The admission token is redacted from dial errors. New test flag `--wait-before`. | SR-01, SR-05, SR-06, SR-08 |
| Phone core | Desktop names sanitised. At most 3 extra lanes per direct session. Large listings truncated to fit instead of failing. Late SAF descriptors closed. Version `r04-core-0.4.0`. | SR-03, SR-04, SR-09, SR-10 |
| Android app | Approval prompt cleared only by `connected`, `approval_closed` or the end of the session. Overlay taps ignored on Allow and the confirmation box. Version 0.4.0-proto (code 4). Gradle distribution checksum pinned. | SR-02, SR-11, SR-13 |
| Relay | Canonical tokens only; flaky R0.3 test fixed; version 0.4.0. Deployment still disabled. | SR-07 |
| Toolchain | Go 1.26.12 (`toolchain` line); `x/net` v0.65.0, `x/crypto` v0.62.0; `govulncheck` clean on source and binaries | SR-12 |
| Acceptance | `acceptance/accept-mac.sh` (owner, one command), `lib.sh` (shared checks), `rehearse-host.sh` (simulation). `arr-phone` handles SIGUSR1 as Stop. | SR-16, SR-17 |
| Records | `SECURITY_REVIEW_R04.md`, `QUALIFICATION_R04.md`, `THREAT_MODEL.md` (T24–T27, R10–R12), `PHYSICAL_ACCEPTANCE.md` (rewritten), `ROADMAP.md`, `DECISIONS.md` (D-37–D-41), `relay-worker/docs/TERMS_REVIEW.md` (R0.4 re-check) | — |

**Architecture:** ICE + QUIC unchanged (D-37).

## Results (host and simulation only)

- **Relay:** 25/25, stable over 4 runs. The baseline had 24/25 because of the flaky test.
- **Go:** 29/29, also with `-race`. The 8 new regression tests fail on the baseline wherever they compile.
- **Android:** 46/46 per variant; lint clean; manifest policy PASS.
- **Dependencies:** `govulncheck` none (baseline: 42 standard-library vulnerabilities affecting the code); `npm audit` 0.
- **Acceptance rehearsal:** every scripted check passed.

## Open items

| Gate or item | Status | Next action |
|---|---|---|
| G1 physical acceptance | **Pending** | Owner runs `acceptance/accept-mac.sh` (about 45 minutes). Record the results as physical evidence in `QUALIFICATION_R04.md`. |
| G2 Cloudflare terms | Open | The legal pages are still unreadable here. The owner reads the live agreements, including the version effective 2027-01-15, and obtains written confirmation, or keeps the relay disabled. |
| G3 free account, G4 real quota | Open | Only after G2. SR-14 (duration metering) must be fixed first. |
| SR-14, SR-15, SR-19 | Open (Low or Info) | `ROADMAP.md` R-6b, R-6, R-6c |
| Go 1.26 end of support | When Go 1.28 is released | `ROADMAP.md` R-6d |

## Notes for the next agent

- **Sandbox limits:**
  - Background processes die between shell calls, and `/tmp` is not kept.
  - HOME is read-only.
  - Only loopback local connections work.
  - An HTTP proxy is set in the environment: use `--noproxy '*'` / `NO_PROXY` for local addresses.
  - vuln.go.dev, storage.googleapis.com and cloudflare.com are blocked. dl.google.com, proxy.golang.org, the npm registry, Maven and GitHub work.
- **Go:** proxy.golang.org cannot serve toolchains here. Download `go1.26.12.linux-amd64.tar.gz` from dl.google.com, check it against the `.sha256` beside it, and put it first on `PATH` with `GOTOOLCHAIN=local`.
- **Android SDK and NDK:** `android/scripts/env.sh` defaults to `/projects/sandbox/r03` (platform 36, build-tools 36.0.0, NDK 27.2.12479018 via sdkmanager).
- **Keystores:** `build-apk.sh` creates `signing/test-release.jks` if it is missing. Keystores stay out of Git and out of the delivery.
- **Do not distribute the APKs.**
