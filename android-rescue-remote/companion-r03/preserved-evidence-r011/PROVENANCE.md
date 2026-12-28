# R0.11 · provenance and rerun

Linux amd64, 28 December 2026. Base: R0.10 tip [`0154aebf`](https://github.com/suraj-singh12/android-rescue-bridge/commit/0154aebfcc1c5736b5ade59ba1084fe46423807d) (draft #89). Implementation [`08ea5f03`](https://github.com/suraj-singh12/android-rescue-bridge/commit/08ea5f0371c72c205ad44ff17aeff98d0a222e24) on `feature/r011-storage-integration`. Every artifact below was built from `08ea5f03`'s sources; the kit additionally contains `OWNER-GUIDE.md` and `NOTICES.md` from the following records commit.

| Private artifact | SHA-256 |
|---|---|
| Companion-R011.apk (experimental debug, may offer all shared storage; 24,404,551 bytes) | d72fc2640b6cb9437586d13a51652e5171dcc8996abab5d4ec536d215e7e011e |
| Companion-R011-restricted.apk (selected folders only; 24,404,531 bytes) | a492564960029a2200bb2a5254a616e1bd36b3fadec4382fcdc350ea77c0c2a8 |
| Rescue-R011.zip (Mac kit, 12 files, internal SHA256SUMS; contains both APKs, byte-identical) | c1d038ddcf2cc1d0a2aea7151b5ac1db4e1b9ca307a0d4d304f037f5d89a3f70 |
| arr-desktop-darwin-arm64 | 2df1d6fa2e0427d5958516eb2763a7669d52bea5dac09201820ff297823249be |
| arr-r07-sim-darwin-arm64 | 307e4458af27d07a7446cbd0f3bc4ef5d2bac9126f3628e19aa43c15b2a98cb8 |
| folders.py | e137046221a1a41b608915ebf5764eeefd29c60e550a73ed1dc8d6819b6b5051 |
| restic-darwin-arm64 (official restic 0.20.0, unmodified, as R0.9/R0.10) | 9263cc41641f056b32a09ac133974bed8359d3310d2f42f9e9e46b19760d80bf |
| arrcore.aar (gomobile) | a568e1f9cb6674c54c8b7df0763d6f4bcae6a3e566d3a062c417001e9d7d33da |
| APK signing certificate (R0.9 session debug key, reused) | 4f160394d978f8ec3ae3977c1a56481a99bb33ea3cf60021827ef549e53261b1 |

Both APKs: package `com.androidrescue.remote.companion.r09`, version code 11, minimum API 31, target 36, arm64-v8a and x86_64, 16 KiB aligned, APK Signature Scheme v2 verified ([apk-verification.txt](results/apk-verification.txt)). The release variant was built with a throwaway key only to run the release manifest policy; it is not delivered. The kit was extracted into a fresh folder, its SHA256SUMS verified and its APK compared byte for byte with the standalone APK.

## Signing continuity

Both variants are signed with the R0.9 debug key (keystore SHA-256 `05cac7e7…35ca`, delivered privately since R0.9; never committed), so either updates R0.9, R0.10 or the other variant in place and keeps the pairing, consent, folders and history (D-89). The kit's `install` phase checks the version and that the update did not turn on All files access, and stops on `INSTALL_FAILED_UPDATE_INCOMPATIBLE` instead of uninstalling.

## Sources and tools

As R0.10 (Go 1.26.12, gomobile, Android SDK 36 / build-tools 36.0.0 / NDK 27.2, Corretto 21, Node 24 with Playwright Chromium, ntfy v2.39.0, restic 0.20.0, rest-server 0.15.0, rclone v1.76.1, Syncthing v2.2.0, strelaysrv v2.2.0). Google Play's All files access policy was read on 28 Dec 2026 ([SECURITY.md](SECURITY.md#distribution-and-google-play)); `developer.android.com` returned HTTP 403 from this environment.

## Rerun from companion-r03

```bash
set -eu
export ARR_RESTIC=$(command -v restic) ARR_REST_SERVER=$(command -v rest-server) ARR_RCLONE=$(command -v rclone) \
       ARR_SYNCTHING=$(command -v syncthing) ARR_STRELAYSRV=$(command -v strelaysrv)
W=$HOME/r011-work; rm -rf "$W"; mkdir -p "$W"
( cd core && go vet ./... && go test -short ./... && go test -race -short ./... )
( cd core && ARR_R09_OUT="$W/r011.csv" go test -count=1 -v -run 'TestR011|TestScopeConfinementAndReadOnly' ./internal/e2e ./internal/deskapp )
( cd core && go test -count=1 -v -run 'TestBroad|TestFreeName|TestTrash' ./mobile ./internal/phone )
( cd core && ARR_R011_BENCH=1 ARR_R09_OUT="$W/syncthing-ondemand.csv" go test -count=1 -v -run TestR011SyncthingOnDemand ./internal/stsync )
( cd core && go build -o "$W/arr-desktop" ./cmd/arr-desktop && go build -o "$W/arr-r07-sim" ./cmd/arr-r07-sim )
bash acceptance/r011/rehearse-host-r011.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$(command -v ntfy)" "$W/r011"
bash acceptance/r010/rehearse-host-r010.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$(command -v ntfy)" "$W/r010"
bash acceptance/r09/rehearse-host-r09.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$W/r09" "$(command -v ntfy)"
bash acceptance/r08/rehearse-host-r08.sh "$W/arr-desktop" "$W/arr-r07-sim" "$(command -v ntfy)" "$W/r08"
python3 bench/r011/bench.py "$W/arr-desktop" "$W/arr-r07-sim" "$(command -v ntfy)" "$W/bench" "$W/bench-r011.csv" 5000 256
node acceptance/r011/desktop-gallery.mjs "$W/arr-r07-sim" "$W/desktop-gallery" "$W/gallery-work"
( cd android && . scripts/env.sh && scripts/build-core-aar.sh ../core companion/libs/arrcore.aar && \
  rm -rf companion/build/outputs/apk companion/build/intermediates/incremental/package* && \
  ./gradlew :companion:testDebugUnitTest --rerun :companion:lintDebug :companion:assembleDebug :companion:assembleRestricted \
            :companion:checkDebugManifestPolicy :companion:checkRestrictedManifestPolicy :companion:checkReleaseManifestPolicy )
for c in arr-desktop arr-r07-sim; do (cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$W/$c-darwin-arm64" ./cmd/$c); done
bash acceptance/r011/package-r011.sh android/companion/build/outputs/apk/debug/companion-debug.apk \
  android/companion/build/outputs/apk/restricted/companion-restricted.apk "$W/arr-desktop-darwin-arm64" "$W/arr-r07-sim-darwin-arm64" \
  restic-darwin-arm64 "$W/delivery"
```

Sign the debug and restricted APKs with the R0.9 debug keystore (as the SDK's `debug.keystore`). Use fresh work folders for the older kits' rehearsals (they reuse their folders). Verify this record from within the directory with `shasum -a 256 -c SHA256SUMS`.
