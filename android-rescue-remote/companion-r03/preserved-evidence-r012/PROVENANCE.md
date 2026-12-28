# R0.12 · provenance and rerun

Linux amd64, 28 December 2026. Base: R0.11 tip [`ee51caeb`](https://github.com/suraj-singh12/android-rescue-bridge/commit/ee51caeb) (draft #90). Implementation [`12ff0c1d`](https://github.com/suraj-singh12/android-rescue-bridge/commit/12ff0c1d21bc1e2541cb9384b05dd1c929dff7fd) on `feature/r012-native-syncthing`. Every artifact below was built from `12ff0c1d`'s sources; the kit additionally contains `OWNER-GUIDE.md`, `NOTICES.md`, `CORRESPONDING_SOURCE.md` and the licence texts from the following records commit.

| Private artifact | SHA-256 |
|---|---|
| Companion-R012.apk (debug, universal, with the engine; 42,652,938 bytes) | 2e504ae54ef9da91ddc897fc6c54026e3b5b2c4b01fa9244cf83bf43278d60f3 |
| Companion-R012-arm64-v8a.apk (debug, for physical evaluation; 20,696,668 bytes) | c77024fd1bd2abf1d734224730b379685b5f5f65f4a444b6d87641cde99d5932 |
| Companion-R012-x86_64.apk (debug; 22,293,954 bytes) | a0ff1e153dea52442b14035005fa4a7cb7fbbf6f9323f377d2f17f3bc8b2eb9d |
| Companion-R012-restricted.apk (universal, no engine, no All files access; 24,944,263 bytes) | 1aa601ad1fd18e5351be643194e23ffd034a91a997408e1052566b7a1305c6b2 |
| Rescue-R012.zip (Mac kit, 18 files, internal SHA256SUMS; contains Companion-R012.apk and the restricted APK, byte-identical) | dc5159bfcd11436c72fd8d8716f2e28bc509da71d95729bef4a19bc3b6570f4f |
| arr-desktop-darwin-arm64 | 91ce0f9f9662ebe798bf85fe1ca77b0d4d13cbb5bf8b8468c44ebf285dbb5f1d |
| arr-r07-sim-darwin-arm64 | d825ca99379abb1eb01f4364c66da5add0b3d58110187c98f8e9b14021d58698 |
| syncthing-darwin-arm64 (official Syncthing v2.2.0 macOS program, unmodified) | ff0f569eeb6e82a2db779d43db168b55ba3fe9af56e40147426b7519ce0f6f73 |
| restic-darwin-arm64 (official restic 0.20.0, as R0.9–R0.11) | 9263cc41641f056b32a09ac133974bed8359d3310d2f42f9e9e46b19760d80bf |
| libsyncthingnative.so arm64-v8a / x86_64 (built from source) | 269df83f0af1d50bda754ae81e39d690091eff3ddb501f5fdea9c2fe4e102198 / e88ba58d0145e3d22a82ba7a17a15e685f5c48710dc6a32f698ecf4d879b8bf2 |
| syncthing-source-v2.2.0.tar.gz (in R012-syncthing-corresponding-source.zip) | 52c5d17cb293e491485f284f4148cb9d0379c68c087179d350ee7bbb993b5540 |
| arrcore.aar (gomobile) | 63116f30b0fb02ecc3dac10dcaaf33007c19ee385bc596ff604f3d975bbd075f |
| APK signing certificate (R0.9 session debug key, reused) | 4f160394d978f8ec3ae3977c1a56481a99bb33ea3cf60021827ef549e53261b1 |

All APKs: package `com.androidrescue.remote.companion.r09`, version code 12, minimum API 31, target 36, APK Signature Scheme v2 verified, zipalign 16 KiB; debug APKs extract native code at install, engine ELF segments 16 KiB aligned ([apk-verification.txt](results/apk-verification.txt)). The release variant was built with a throwaway key only to run its manifest policy; it is not delivered. The kit was extracted into a fresh folder, its SHA256SUMS verified, and both APKs compared byte for byte with the standalone files.

## Signing continuity

Every variant and ABI build is signed with the R0.9 debug key (keystore SHA-256 `05cac7e7…35ca`, delivered privately since R0.9; never committed), so R0.12 updates R0.9–R0.11 in place and keeps the pairing, consent, folders and history (D-101). The kit's `install` phase checks the version and stops on `INSTALL_FAILED_UPDATE_INCOMPATIBLE` instead of uninstalling.

## Sources and tools

As R0.11 (Go 1.26.12, gomobile, Android SDK 36 / build-tools 36.0.0 / NDK 27.2.12479018, Corretto 21, Node 24 with Playwright Chromium, ntfy v2.39.0, restic 0.20.0, rest-server 0.15.0, rclone v1.76.1, Syncthing v2.2.0 linux-amd64 and strelaysrv v2.2.0 for host tests), plus `syncthing-source-v2.2.0.tar.gz` and the official `syncthing-macos-arm64-v2.2.0.zip` (`03b1a6e6…e44357`), both checked against the v2.2.0 release's `sha256sum.txt.asc`.

## Rerun from companion-r03

```bash
set -eu
export ARR_RESTIC=$(command -v restic) ARR_REST_SERVER=$(command -v rest-server) ARR_RCLONE=$(command -v rclone) \
       ARR_SYNCTHING=$(command -v syncthing) ARR_STRELAYSRV=$(command -v strelaysrv)
W=$HOME/r012-work; rm -rf "$W"; mkdir -p "$W"
( cd core && go vet ./... && go test -short ./... && go test -race -short ./... )
( cd core && go test -count=1 -v -run 'TestR012|TestSync' ./internal/deskapp ./mobile && go test -count=1 -v ./internal/stsync )
( cd core && ARR_R012_BENCH=1 ARR_R012_OUT="$W/bench-sync-r012.csv" go test -count=1 -timeout 50m -run TestR012BenchIntegratedSync ./internal/deskapp )
( cd core && go build -o "$W/arr-desktop" ./cmd/arr-desktop && go build -o "$W/arr-r07-sim" ./cmd/arr-r07-sim )
bash acceptance/r012/rehearse-host-r012.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$(command -v ntfy)" "$ARR_SYNCTHING" "$W/r012"
bash acceptance/r011/rehearse-host-r011.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$(command -v ntfy)" "$W/r011"
bash acceptance/r010/rehearse-host-r010.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$(command -v ntfy)" "$W/r010"
bash acceptance/r09/rehearse-host-r09.sh "$W/arr-desktop" "$W/arr-r07-sim" "$ARR_RESTIC" "$W/r09" "$(command -v ntfy)"
bash acceptance/r08/rehearse-host-r08.sh "$W/arr-desktop" "$W/arr-r07-sim" "$(command -v ntfy)" "$W/r08"
# R0.11 comparison: build R0.11's programs from ee51caeb into $W/r011bin first (git worktree), then for each build:
python3 bench/r011/bench.py "$W/arr-desktop" "$W/arr-r07-sim" "$(command -v ntfy)" "$W/bench" "$W/bench-live-r012.csv"
python3 bench/r011/bench.py "$W/arr-desktop" "$W/arr-r07-sim" "$(command -v ntfy)" "$W/bench1g" "$W/bench-live-1GiB-r012.csv" 1 1024
node acceptance/r012/desktop-gallery.mjs "$W/arr-r07-sim" "$W/desktop-gallery" "$W/gallery-work" "$ARR_SYNCTHING" "$ARR_STRELAYSRV"
node acceptance/r011/desktop-gallery.mjs "$W/arr-r07-sim" "$W/desktop-gallery-r011" "$W/gallery-work-r011"
( cd android && . scripts/env.sh && scripts/build-syncthing.sh /path/to/syncthing-source-v2.2.0.tar.gz "$PWD/companion/build/syncthing-native" && \
  scripts/build-core-aar.sh ../core companion/libs/arrcore.aar && \
  rm -rf companion/build/outputs/apk companion/build/intermediates/apk companion/build/intermediates/incremental/package* && \
  ./gradlew :companion:testDebugUnitTest --rerun :companion:lintDebug :companion:assembleDebug :companion:assembleRestricted \
            :companion:checkDebugManifestPolicy :companion:checkRestrictedManifestPolicy :companion:checkReleaseManifestPolicy )
for c in arr-desktop arr-r07-sim; do (cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$W/$c-darwin-arm64" ./cmd/$c); done
A=android/companion/build/outputs/apk
bash acceptance/r012/package-r012.sh $A/debug/companion-universal-debug.apk $A/restricted/companion-universal-restricted.apk \
  "$W/arr-desktop-darwin-arm64" "$W/arr-r07-sim-darwin-arm64" restic-darwin-arm64 syncthing-darwin-arm64 "$W/delivery"
```

Sign the debug and restricted APKs with the R0.9 debug keystore (as the SDK's `debug.keystore`). Ports 22000/22001 must be free for the kit's simulated synchronisation. Use fresh work folders for the older kits' rehearsals. Verify this record from within the directory with `shasum -a 256 -c SHA256SUMS`.
