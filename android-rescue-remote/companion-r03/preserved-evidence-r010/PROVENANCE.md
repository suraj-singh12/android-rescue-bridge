# R0.10 · provenance and rerun

Linux amd64, 28 December 2026. Base: R0.9 tip [`d6d08d2a`](https://github.com/suraj-singh12/android-rescue-bridge/commit/d6d08d2a058629dbd8523d3899ce88f0af1f7f24) (draft #88). Implementation [`4ce442a7`](https://github.com/suraj-singh12/android-rescue-bridge/commit/4ce442a7ae7eb80e194a0166a3a92bb7464dfb9d) on `feature/r010-unified-recovery`. Every artifact below was built from `4ce442a7`'s sources; the kit additionally contains `OWNER-GUIDE.md` and `NOTICES.md` from the following records commit.

| Private artifact | SHA-256 |
|---|---|
| Companion-R010.apk (debug, 24,311,187 bytes) | da2b19766793a652cc941bec2b5a99633b2422bad9e1470b858fe7be20ead2d1 |
| Rescue-R010.zip (Mac kit, 10 files, internal SHA256SUMS) | bf15b0e03636d2b31a7e94675ff5a03a5e6a7cf594d747aad3f36d504faabcaa |
| arr-desktop-darwin-arm64 | b37e55592db28b6208e2aaa35de19bea5c952c44da75a7dfaaf4ab1632b368e3 |
| arr-r07-sim-darwin-arm64 | 5b6ce07e7bf26b8a962bf405d9b585eedfd2035fa7a9f613716b82affc82d3f6 |
| restic-darwin-arm64 (official restic 0.20.0, unmodified, same file as R0.9) | 9263cc41641f056b32a09ac133974bed8359d3310d2f42f9e9e46b19760d80bf |
| arrcore.aar (gomobile) | 90b5a34a57acf9295bfed0a05f1d9191a33e5e1c920f5c371849b4a7bd4027ab |
| APK signing certificate (R0.9 session debug key, reused) | 4f160394d978f8ec3ae3977c1a56481a99bb33ea3cf60021827ef549e53261b1 |

Package `com.androidrescue.remote.companion.r09`, version code 10, 0.10.0-proto-debug, minimum API 31, target 36, arm64-v8a and x86_64, 16 KiB aligned, APK Signature Scheme v2 verified ([apk-verification.txt](results/apk-verification.txt)). The release variant was built with a throwaway key only to run the release manifest policy; it is not delivered.

## Signing continuity

R0.10 is signed with the R0.9 debug key (keystore SHA-256 `05cac7e7…35ca`, delivered privately with R0.9 and again with R0.10; never committed). Same package and certificate, higher version code: `adb install -r` updates R0.9 in place and keeps the pairing, ongoing-recovery consent, recovery folders, history and stop code (D-79). The kit's `install` phase checks the version after installing and stops on `INSTALL_FAILED_UPDATE_INCOMPATIBLE` instead of uninstalling. Anyone holding the keystore can sign an update of this debug app; keep it private and hand it to the next agent for R0.11.

## Sources and tools

| Tool | Version and origin |
|---|---|
| Go | 1.26.12 (as R0.9), `GOTOOLCHAIN=local` |
| gomobile | v0.0.0-20260821151724-5c0595f4cdbb (as R0.8) |
| Android | Corretto JDK 21.0.13, SDK platform 36, build-tools 36.0.0, NDK 27.2.12479018, Gradle 8.14.9 wrapper, AGP 8.13.2 (as R0.9) |
| Node | 24.24.0; Playwright with Chromium (pre-installed) |
| ntfy | v2.39.0 official linux_amd64 release, loopback only |
| restic, rest-server, rclone, Syncthing, strelaysrv | as R0.9, for the R0.9 regression |
| Syncthing-Fork release metadata, manifest, `libsyncthingnative.zip` v2.2.0.2 | GitHub API and release assets, read 28 Dec 2026 ([evaluation](SYNCTHING_EMBEDDING.md)) |

## Rerun from companion-r03

```bash
set -eu
export ARR_RESTIC=$(command -v restic) ARR_REST_SERVER=$(command -v rest-server) ARR_RCLONE=$(command -v rclone) \
       ARR_SYNCTHING=$(command -v syncthing) ARR_STRELAYSRV=$(command -v strelaysrv)
W=$HOME/r010-work; mkdir -p "$W"
( cd core && go vet ./... && go test -short ./... && go test -race -short ./... )
( cd core && ARR_R09_OUT="$W/r010.csv" go test -count=1 -v -run 'TestR010|TestScopeConfinementAndReadOnly' ./internal/e2e ./internal/deskapp )
( cd core && go test -count=1 -v ./internal/phone ./mobile -run 'TestFreeName|TestTrash|TestManage' )
( cd core && go build -o "$W/arr-desktop" ./cmd/arr-desktop && go build -o "$W/arr-r07-sim" ./cmd/arr-r07-sim )
bash acceptance/r010/rehearse-host-r010.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$(command -v ntfy)" "$W/r010-rehearsal"
bash acceptance/r09/rehearse-host-r09.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$W/r09-rehearsal" "$(command -v ntfy)"
bash acceptance/r08/rehearse-host-r08.sh "$W/arr-desktop" "$W/arr-r07-sim" "$(command -v ntfy)" "$W/r08-rehearsal"
python3 bench/r010/bench.py "$W/arr-desktop" "$W/arr-r07-sim" "$(command -v ntfy)" "$W/bench" "$W/bench-r010.csv"
node acceptance/r010/desktop-gallery.mjs "$W/arr-r07-sim" "$W/desktop-gallery" "$W/gallery-work"
( cd android && . scripts/env.sh && scripts/build-core-aar.sh ../core companion/libs/arrcore.aar && \
  ./gradlew :companion:testDebugUnitTest --rerun :companion:lintDebug :companion:assembleDebug \
            :companion:checkDebugManifestPolicy :companion:checkReleaseManifestPolicy )
for c in arr-desktop arr-r07-sim; do (cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$W/$c-darwin-arm64" ./cmd/$c); done
bash acceptance/r010/package-r010.sh android/companion/build/outputs/apk/debug/companion-debug.apk \
  "$W/arr-desktop-darwin-arm64" "$W/arr-r07-sim-darwin-arm64" restic-darwin-arm64 "$W/delivery"
```

Sign the debug APK with the R0.9 debug keystore (place it as the SDK's `debug.keystore`) or the update will not install over R0.9. Delete `companion/build/outputs/apk` and `companion/build/intermediates/incremental/packageDebug` before a delivery build: incremental packaging once left the APK 12 MB larger with unused space. `checkReleaseManifestPolicy` needs any throwaway release key (`ARR_KEYSTORE` and friends). Verify this record from within the directory with `shasum -a 256 -c SHA256SUMS`.
