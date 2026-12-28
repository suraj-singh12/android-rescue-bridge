# R0.9 · provenance and rerun

Linux amd64, 28 December 2026. Base: R0.8 tip [`df84794f`](https://github.com/suraj-singh12/android-rescue-bridge/commit/df84794fb6e7c916c88fa70040898581e283ca22) (draft #87). Implementation [`e74b549c`](https://github.com/suraj-singh12/android-rescue-bridge/commit/e74b549c1da882db0664a63cb38402d133196394) on `feature/r09-recovery-engines`. Every artifact below was built from `e74b549c`'s sources; the kit additionally contains `OWNER-GUIDE.md` and `NOTICES.md` from the following records commit.

| Private artifact | SHA-256 |
|---|---|
| Companion-R09.apk (debug) | 82530a7af7587a60077767e1849faff93c5a0bd733cec4038e9fcb641dc9330f |
| Rescue-R09.zip (Mac kit, 10 files, internal SHA256SUMS) | b42fb5c084e05486b3db180cfa9c280d67ca31ccca7f4c615d29e496955205fa |
| arr-desktop-darwin-arm64 | 415a162df8e74fd79346574dad368d65be3067c779f68b0a8201ebd822858a67 |
| arr-r07-sim-darwin-arm64 | 056442b5bf77f8533742ca205073bbff83fffce9f034becd0d422463bfdba871 |
| restic-darwin-arm64 (official restic 0.20.0, unmodified; `.bz2` `0962c515…77dfb7` from restic's SHA256SUMS) | 9263cc41641f056b32a09ac133974bed8359d3310d2f42f9e9e46b19760d80bf |
| arrcore.aar (gomobile) | d50e07d24da508e6639bdd0267a72ea22ba38859ce5e166ece36ba79819109e6 |
| APK signing certificate (new R0.9 session debug key) | 4f160394d978f8ec3ae3977c1a56481a99bb33ea3cf60021827ef549e53261b1 |

Package `com.androidrescue.remote.companion.r09`, version code 9, 0.9.0-proto-debug, minimum API 31, target 36, arm64-v8a and x86_64, 16 KiB aligned, APK Signature Scheme v2 verified ([apk-verification.txt](results/apk-verification.txt)). The release variant was built with a throwaway key only to run the release manifest policy; it is not delivered.

## Signing and enrolment continuity

The R0.7/R0.8 session debug key (`ef1f1ebb…`) was not archived, so R0.9 cannot update R0.8 in place. R0.9 therefore installs as a **separate package** (`.r09`, D-71) and the Mac side stays compatible with R0.8 phones:

1. Keep Companion R0.8 installed. Its pairing, consent and stop code keep working with the R0.9 Mac kit; saved copies need no phone change beyond "Allow scheduled copies".
2. Optionally install R0.9 (`bash accept-r09.sh install`) and pair it as a new phone to see the saved-copy line on the phone. Then turn off ongoing recovery in R0.8 and remove that computer, and forget the old entry on the Mac. Saved copies of both entries stay on the Mac.
3. Never uninstall an app that holds the only copy of real data.

The R0.9 debug keystore is delivered privately to the owner with the build (not committed). Give it to the next agent so R0.10 can update R0.9 in place; anyone holding it can sign an update of the R0.9 debug app.

## Sources and tools

| Tool | Version and origin |
|---|---|
| Go | 1.26.12 (`dl.google.com/go/go1.26.12.linux-amd64.tar.gz`, SHA-256 `625e6b3f…99b9f1f`; go.dev's checksum list was not reachable, the archive came over HTTPS from Google), `GOTOOLCHAIN=local` |
| gomobile | v0.0.0-20260821151724-5c0595f4cdbb (as R0.8) |
| Android | Corretto JDK 21.0.13, SDK platform 36, build-tools 36.0.0 (35.0.0 fetched by AGP), NDK 27.2.12479018, Gradle 8.14.9 wrapper, AGP 8.13.2 |
| Node | 24.24.0; Playwright 1.62.0-alpha with Chromium 1232 (pre-installed) |
| restic | 0.20.0 linux_amd64 and darwin_arm64, rest-server 0.15.0, from GitHub releases, verified against their SHA256SUMS |
| rclone | v1.76.1 linux-amd64 (tests) and osx-arm64 (kit pin), verified against SHA256SUMS |
| Syncthing | v2.2.0 linux-amd64 and macos-arm64 zip, strelaysrv v2.2.0 (from `syncthing/relaysrv`), verified against `sha256sum.txt.asc` |
| ntfy | v2.39.0 official linux_amd64 release (R0.8 used a source build of the same version) |

Research sources are pinned in [ENGINES.md](ENGINES.md#primary-sources-pinned).

## Rerun from companion-r03

```bash
set -eu
export ARR_RESTIC=$(command -v restic) ARR_REST_SERVER=$(command -v rest-server) ARR_RCLONE=$(command -v rclone) \
       ARR_SYNCTHING=$(command -v syncthing) ARR_STRELAYSRV=$(command -v strelaysrv)
(cd relay-worker && npm ci && npm test)
( cd core && go vet ./... && go test -short ./... && go test -race -short ./... )
( cd core && ARR_R09_OUT=/tmp/r09.csv go test -count=1 -v -timeout 40m -run 'TestR09|TestRealSyncthing' ./internal/e2e ./internal/stsync )
( cd core && ARR_R09_BENCH=1 ARR_R09_OUT=/tmp/bench-syncthing.csv go test -count=1 -v -timeout 30m -run TestR09BenchSyncthing ./internal/stsync )
python3 bench/r09/bench.py "$ARR_RESTIC" "$ARR_RCLONE" /tmp/bench9 > /tmp/bench-engines.csv
( cd core && go build -o /tmp/arr-desktop ./cmd/arr-desktop && go build -o /tmp/arr-r07-sim ./cmd/arr-r07-sim )
bash acceptance/r09/rehearse-host-r09.sh /tmp/arr-desktop /tmp/arr-r07-sim "$ARR_RESTIC" /tmp/r09-rehearsal "$(command -v ntfy)"
bash acceptance/r08/rehearse-host-r08.sh /tmp/arr-desktop /tmp/arr-r07-sim "$(command -v ntfy)" /tmp/r08-rehearsal
node acceptance/r09/desktop-gallery.mjs /tmp/arr-r07-sim "$ARR_RESTIC" "$ARR_SYNCTHING" /tmp/desktop-gallery
( cd android && . scripts/env.sh && scripts/build-core-aar.sh ../core companion/libs/arrcore.aar && \
  ./gradlew :companion:testDebugUnitTest --rerun :companion:lintDebug :companion:assembleDebug \
            :companion:checkDebugManifestPolicy :companion:checkReleaseManifestPolicy )
for c in arr-desktop arr-r07-sim; do (cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o /tmp/$c-darwin-arm64 ./cmd/$c); done
bash acceptance/r09/package-r09.sh android/companion/build/outputs/apk/debug/companion-debug.apk \
  /tmp/arr-desktop-darwin-arm64 /tmp/arr-r07-sim-darwin-arm64 restic-darwin-arm64 /tmp/delivery
```

The inherited real-ntfy groups still need spacing or a fresh server between them (R0.8). `checkReleaseManifestPolicy` needs any throwaway release key (`ARR_KEYSTORE` and friends). Verify this record from within the directory with `shasum -a 256 -c SHA256SUMS`.
