# R0.7 · provenance and rerun

Linux amd64, 27 December 2026. Base: R0.6 tip [`45e015c9`](https://github.com/suraj-singh12/android-rescue-bridge/commit/45e015c988ef91fd13e6f148eda63a7792f53282) (draft #85). Implementation [`40595158`](https://github.com/suraj-singh12/android-rescue-bridge/commit/40595158ac799f73daffb2ebb6dbc7699a907ad1). All artifacts below were built from that commit's sources; documentation and evidence commits follow it without code changes.

| Private artifact | SHA-256 |
|---|---|
| Companion-R07.apk (debug) | fdc62273ac2fb98eba5e3f0d563ead86fa75b5603a0a0dad6918ac53b2a6eb3e |
| Rescue-R07.zip (Mac kit) | 1037824cc6d616ebaedced80cb38c57ada449876022e147283a3d24d5e7ab5cd |
| arr-desktop-darwin-arm64 | e152ef4ee55a3872e158345943e71ca0e95876588a0feac3f399637285e2cb17 |
| arr-r07-sim-darwin-arm64 | c961c225469d172b03233ca6658f4e9fa24464908287c7d25705183e197bbcd1 |
| arrcore.aar (gomobile) | 4c4e7aa49c6ef6f1120bf17e277d865469380b638d686eec0f19bd6541da0d63 |
| APK signing certificate (session debug key) | ef1f1ebb5fa313279bbf777a3c3e2155b5b3c6b6bb36c2f46f4f31fe06349797 |

Package `com.androidrescue.remote.companion.r07`, version code 7, 0.7.0-proto-debug, minimum API 31, target 36, arm64-v8a and x86_64, 16 KiB aligned, APK signature scheme v2 verified. The R0.6 debug key was not archived, so this build has its own package and installs beside R0.6 (D-51). The release variant was built with a throwaway key only to inspect its manifest; it is not delivered. No signing key is archived.

The Mac kit's internal SHA256SUMS covers 7 files. A clean extraction verified every digest, byte-identity of the APK, Mach-O arm64 headers and bash syntax. Gatekeeper, Swift compilation and execution need a Mac.

## Toolchain

Go 1.26.12 (direct download; the proxy's toolchain host was blocked), gomobile v0.0.0-20260821151724-5c0595f4cdbb, Corretto JDK 21, SDK platform and build tools 36, NDK 27.2.12479018, Gradle 8.14.9 wrapper, Node 24.24.0, Playwright Chromium 1232. Local mailbox: open-source ntfy server v2.39.0 at `052c966959cb0706943aed8359a0e627c2535d3e`, built with `-tags noserver_webapp,nofirebase,nopayments`.

## Rerun from companion-r03

```bash
set -eu
( cd core && go vet ./... && go test -short ./... && go test -race -short ./... )
ntfy serve --listen-http 127.0.0.1:18080 --base-url http://127.0.0.1:18080 \
  --visitor-message-daily-limit 250 --message-size-limit 4k --cache-duration 12h &
( cd core && ARR_R07_OUT=/tmp/r07.csv go test -count=1 -timeout 28m -run 'TestR07MailboxNATMatrix|TestR07Resilience' -v ./internal/e2e )
( cd core && ARR_NTFY_URL=http://127.0.0.1:18080 go test -run TestRealNtfy -v ./internal/rendezvous )
( cd core && ARR_R07_MAILBOX=http://127.0.0.1:18080 go test -run 'TestR07RealNtfyServer|TestR07CheckInCost' -v ./internal/e2e )
( cd core && go build -o /tmp/arr-desktop ./cmd/arr-desktop && go build -o /tmp/arr-r07-sim ./cmd/arr-r07-sim )
bash acceptance/r07/rehearse-host-r07.sh /tmp/arr-desktop /tmp/arr-r07-sim "$(command -v ntfy)" /tmp/r07-rehearsal
node acceptance/r07/desktop-gallery.mjs /tmp/arr-r07-sim /tmp/desktop-gallery
( cd android && . scripts/env.sh && scripts/build-core-aar.sh ../core companion/libs/arrcore.aar && \
  ./gradlew :companion:testDebugUnitTest :companion:lintDebug :companion:assembleDebug \
            :companion:checkDebugManifestPolicy :companion:checkReleaseManifestPolicy )
for c in arr-desktop arr-r07-sim; do (cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o /tmp/$c-darwin-arm64 ./cmd/$c); done
bash acceptance/r07/package-r07.sh android/companion/build/outputs/apk/debug/companion-debug.apk /tmp/arr-desktop-darwin-arm64 /tmp/arr-r07-sim-darwin-arm64 /tmp/delivery
```

`checkReleaseManifestPolicy` needs a release signing config (`ARR_KEYSTORE` and friends) because `assembleRelease` validates it; any throwaway key works. Verify this record from within the directory with `shasum -a 256 -c SHA256SUMS`.
