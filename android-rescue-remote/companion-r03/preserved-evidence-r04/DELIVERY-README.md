# Android Rescue Remote R0.4 — delivery

R0.4 is an independent security review with fixes, and physical acceptance preparation, for the R0.3 Companion prototype.

**Status:**
- Stopped at the **physical acceptance gate (G1)**. Physical validation is **pending**.
- Nothing was pushed, merged, published or deployed. Nothing was spent (₹0).
- The relay deployment stays disabled.

**Evidence class:** source review, host tests, host builds and host simulation. No phone, emulator, Mac or Cloudflare deployment was used.

## Start here

| File | What it is |
|---|---|
| `SECURITY_FINDINGS.md` | Findings SR-01…SR-19: 13 fixed with regression tests, 1 procedure correction, 5 open or accepted. Also the Cloudflare terms outcome. |
| `acceptance/README.md` | **Physical acceptance:** one command on an Apple-silicon Mac, about 45 minutes |
| `HANDOFF.md` | State, open gates and next safe action |
| `QUALIFICATION.md` | Test results before and after, artifact hashes, what was not executed |
| `patch/` | `0001-Android-Rescue-Remote-R0.4-security-review-fixes-and.patch` and `APPLY.md` |

## Contents

| Folder | Contents |
|---|---|
| `patch/` | The single R0.4 commit as a `git am` patch, and apply instructions |
| `source/` | Every added or modified file at the R0.4 commit, in repository layout (`CHANGED_FILES.txt`); nothing was deleted |
| `acceptance/` | `accept-mac.sh`, `lib.sh`, the acceptance APK (`arr-companion-0.4.0-proto-debug.apk`), `arr-desktop-darwin-arm64`, the local relay source and its own `SHA256SUMS` (checked by the script) |
| `apk/` | `arr-companion-0.4.0-proto-release-TESTKEY.apk` (for use after G2/G3: `wss://` only), `apk-verification.txt` and `SHA256SUMS` |
| `test-artifacts/` | Android test reports (HTML and XML), lint, manifest policy, Gradle and gomobile logs; Go test and race logs; relay results; the acceptance rehearsal (simulation) |
| `evidence/baseline/` | The R0.3 tree re-run before any change: relay 24/25, Go tests, `govulncheck` with Go 1.25.1 (42 vulnerabilities affecting the code), `npm audit`, the R0.4 regression tests failing on the baseline, and the token-flakiness analysis |
| `evidence/final/` | `govulncheck` on source and on the shipped binaries (none), `npm audit` (0), ShellCheck, `go vet`, the Android build console |
| `evidence/terms/` | The Cloudflare terms re-check: access attempts (HTTP 403 / 000), official docs source commit and the 7 files fetched |

## Verify

```bash
shasum -a 256 -c SHA256SUMS                 # whole delivery (macOS; sha256sum -c on Linux)
(cd acceptance && shasum -a 256 -c SHA256SUMS)
```

## Safety notes

- Both APKs are **TEST builds**. The release key's password is public, and the debug build accepts `ws://` to a private LAN relay. Never distribute them. The acceptance script uninstalls the app at the end.
- The desktop client is ad-hoc signed and not notarised. The script removes the macOS quarantine flag only after the checksum check.
- Only synthetic data is used. The evidence contains no invite, relay key or real admission token. `SECRET-ADMISSION-TOKEN-…` in `evidence/baseline` is the synthetic test value that shows the leak SR-08 fixed.
- Keystores are not included.
