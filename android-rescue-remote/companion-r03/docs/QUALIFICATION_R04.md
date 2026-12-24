# R0.4 qualification record

> **Evidence class: HOST TESTS, HOST BUILDS and SIMULATION.** There was no phone, no emulator (no `/dev/kvm`), no Mac and no Cloudflare deployment. **Physical validation is pending** (`PHYSICAL_ACCEPTANCE.md`, gate G1).

Source: branch `experimental/rescue-remote`, baseline `06f1faa737317ff715f1564625891bccaf4d734c`, plus the R0.4 patch (`0001-*.patch` in the delivery). Evidence paths refer to the delivery archive.

## Environment

- **Host:** Linux x86_64, 8 CPUs, sandboxed. Outbound UDP is blocked, and local connections work on loopback only.
- **Toolchain:**
  - Go **1.26.12**, from `dl.google.com`; its SHA-256 `625e6b3f…9f1f` matched the published `.sha256`.
  - Node 24.24.0, wrangler 4.177.0.
  - JDK 21.0.13.1, AGP 8.13.2, Gradle 8.14.9 (distribution SHA-256 pinned).
  - Android SDK platform 36 rev 2, build-tools 36.0.0, NDK r27c.
  - gomobile `v0.0.0-20260821151724-5c0595f4cdbb` (unchanged pin, built with Go 1.26.12).
- **Vulnerability data:** `golang/vulndb` commit `f764e30d5e27e614a783fcc8692f29c18c7a55e5` (4,999 OSV entries, indexed locally because vuln.go.dev was unreachable); `govulncheck` v1.11.0; npm registry advisories.

## Results

| Check | Baseline (R0.3 tree) | R0.4 | Evidence |
|---|---|---|---|
| Relay `npm test` (deploy guard + suites) | **24/25.** `02-token` `flipped_mac_bit` failed (SR-07, flaky in 25.6 % of runs) | **25/25** in 4 consecutive runs, plus the rehearsal's local relay | `baseline/relay-npm-test.log`, `final/relay-npm-test.log`, `final/relay-results.jsonl` |
| Go `go vet ./...` | OK (Go 1.25.1) | OK (Go 1.26.12) | `final/go-vet.log` |
| Go `go test ./...` | 21/21 | **29/29** (21 + 8 R0.4 regression tests) | `baseline/go-test.log`, `final/go-test.log` |
| Go `go test -race ./...` | not re-run | **29/29, no race** | `final/go-test-race.log` |
| R0.4 regression tests run on the baseline | 5 of 5 that compile against it **fail**. A 6th ad-hoc test shows the 10,000-file listing failing. SR-01, SR-09 and SR-10 need new APIs, so they do not compile there. | all pass | `baseline/regression-tests-on-baseline.txt` |
| `govulncheck` (source) | **42** standard-library vulnerabilities affecting the code, plus 8 + 20 not called (x/net, x/crypto) | **No vulnerabilities found** | `baseline/govulncheck-go1.25.1*.txt`, `final/govulncheck.txt` |
| `govulncheck -mode=binary` | — | `arr-desktop-darwin-arm64` and `libgojni.so` (arm64-v8a, x86_64): none | `final/govulncheck-binaries.txt` |
| `npm audit` | 0 | 0 | `baseline/npm-audit.json`, `final/npm-audit.txt` |
| Android unit tests (JVM + Robolectric, fake core) | 45 per variant (R0.3 record) | **46/46** debug, **46/46** release | `android/reports/tests/` |
| Android lint / manifest policy | clean / PASS | **No issues found** / **PASS** (debug, release) | `android/reports/lint/`, `android/reports/manifest-policy/` |
| APK verification | — | apksigner OK; 16 KB alignment OK for both ABIs; minSdk 31, target 36 | `android/apk-verification.txt` |
| Reproducibility | — | The gomobile AAR is reproducible: identical in consecutive builds. Two `arr-desktop` darwin/arm64 builds from the final tree are identical (`cmp`). The APKs are **not** byte-reproducible: the release APK differed between an incremental and a clean build of the same inputs. The delivered APKs come from a clean build. | hashes below |
| Shell scripts | — | `bash -n` and ShellCheck 0.12.0 (`-S warning`): clean | `final/shellcheck.txt` |
| Independent re-review of the R0.4 diff (clean-context reviewer) | — | Code fixes confirmed correct. Nine follow-ups, all fixed before delivery: the acceptance script ignored Ctrl-C; check A6 could not fail on a dropped connection; the partial-folder guard was case-sensitive on macOS; `--lanes` above the cap; a name could end in a space; invisible filler characters; the Go version was not enforced with `GOTOOLCHAIN=local`; a stale comment; `.dev.vars` permissions, bind address and reuse of a stale invite. | this table; `git diff` |
| Acceptance rehearsal (`acceptance/rehearse-host.sh`, simulated phone `arr-phone`, local workerd, 128 MiB) | — | **every scripted check passed** (table below) | `rehearsal/` |

### Acceptance rehearsal (SIMULATION, 24 December 2026)

Linux host, relay on 127.0.0.1. The sandbox blocks other local addresses, so ICE could not use host candidates and every session used the relay path. The owner-only questions were not asked.

| Step | Result | Detail |
|---|---|---|
| Relay bound to the given address with the key from `.dev.vars` | PASS | `{"ok":true,"version":"0.4.0","enabled":true}`; the key is not in `ps` arguments; `.dev.vars` removed afterwards |
| A3 recovery and no-clobber | PASS | 23/23 verified, 128 MiB at 80–99 MiB/s over 5 runs, planted file unchanged, `(1)` copies saved |
| A9 second key | PASS | refused: `remote error: tls: bad certificate`; the phone counted 1 prompt |
| A7 Stop mid-transfer (relay) | PASS | `revoked` 0.12 s after Stop (5 s refusal window); no partial file published |
| A6 wait (5 s in the rehearsal), then small and 128 MiB file | PASS | verified, 88–102 MiB/s; the connection stayed up |
| A5-LAN | negative control | no interruption was simulated, and the check correctly reported "0 reconnects" (FAIL branch) |
| A8 after expiry | PASS | `invite expired` |
| No relay key and no invite in the desktop evidence | PASS | grep |

The first rehearsal attempts found two defects in the acceptance script, which are fixed:
- an environment HTTP proxy intercepted the LAN relay connection (`direct_to` now sets `NO_PROXY`);
- the revocation check read the log instead of the JSON report.

They also showed that SR-16 needs the 5 s refusal window, which `arr-phone` now models with `SIGUSR1`, the owner's Stop.

## Delivered binaries

| File | Size (bytes) | SHA-256 | Notes |
|---|---|---|---|
| `arr-companion-0.4.0-proto-debug.apk` | 22,845,298 | `cfc91cd5c202dc0dc2702b853333c4342333961996c79a0eaa975703e3a3af40` | **Acceptance APK.** `com.androidrescue.remote.companion.debug`, 0.4.0-proto-debug (4). Allows `ws://` to a private LAN IPv4 relay. Signed with the build's Android Debug key, cert SHA-256 `c915a884…deb5d`, v2 scheme. |
| `arr-companion-0.4.0-proto-release-TESTKEY.apk` | 22,795,315 | `278ca5d8932879b3803d1fb897d7faec381dda22471b7e27261fae475fb3bc86` | For use after G2/G3 (wss:// only). R8. Public TEST-ONLY key, cert SHA-256 `3270bb2e…92d5`, v3 scheme. |
| `arr-desktop-darwin-arm64` | 9,726,994 | `7e3255c9e736c84b1665f5ccd1ae04b3e632e63ce0df814bc9a6a0078f5f77b4` | Go 1.26.12, CGO off, `-trimpath`. Mach-O arm64, minOS 12.0, **ad-hoc signed** (CodeDirectory flags 0x20002). Not notarised. |
| `arrcore.aar` (inside the APKs) | 8,666,584 | `04aa161fd5188bb96421d9db210099d74322ed56f3e266f2284d8f7165f8d1ca` | `libgojni.so` arm64-v8a and x86_64, LOAD alignment 0x4000 |

The signing keystores are not in the delivery or in Git. The release keystore was regenerated by `build-apk.sh`, so its certificate differs from R0.3's (`cb1180b8…5353`). Uninstall any R0.3 build first. **Never distribute either APK.**

## Not executed

- **Android runtime:** JNI load, real SAF providers, foreground-service and Doze behaviour, network callbacks, battery.
- **macOS:** running the desktop client and Gatekeeper behaviour.
- **Networks:** real Wi-Fi, carriers, IPv6, a deployed relay and real quota enforcement.
- **R0.3 qualification suites** (`arr-qualify`: 160 NAT sessions, loss, resilience, relay failure, large files, concurrency) were **not re-run**. R0.4 does not change NAT traversal, QUIC or relay forwarding. The lane cap is exercised by `TestPhoneCapsExtraLanes` and the mobile end-to-end test with 4 lanes.
- **R0.2 tests and Android Rescue Local:** not run. Both trees are unchanged (`git diff --stat` is limited to `companion-r03/` and the remote documentation).

## Reproduce

From `android-rescue-remote/companion-r03/` with Go 1.26.12 on `PATH`:

```bash
(cd relay-worker && npm ci && npm test)
(cd core && go vet ./... && go test ./... && go test -race ./...)
(cd android && . scripts/env.sh && scripts/build-apk.sh ../core)
(cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w -buildid=" -o arr-desktop-darwin-arm64 ./cmd/arr-desktop)
acceptance/rehearse-host.sh            # simulation of the acceptance sessions
```
