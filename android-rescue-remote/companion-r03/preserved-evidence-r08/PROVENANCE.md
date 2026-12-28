# R0.8 · provenance and rerun

Linux amd64, 28 December 2026. Base: R0.7 tip [`6d429ebd`](https://github.com/suraj-singh12/android-rescue-bridge/commit/6d429ebdbf982b84af80dede2e25a3099ebf48be) (draft #86). Implementation [`6b876ed8`](https://github.com/suraj-singh12/android-rescue-bridge/commit/6b876ed8d373cd90a3b542239190fbae84787719), [`98946a87`](https://github.com/suraj-singh12/android-rescue-bridge/commit/98946a876abbcd1bf5ea61df28d5cd84d8d8aaaf) and [`e30c8b2f`](https://github.com/suraj-singh12/android-rescue-bridge/commit/e30c8b2f81d45c1cb14398e2806302510d28d36f). All artifacts below were built from `e30c8b2f`'s sources; documentation and evidence commits follow it without code changes.

| Private artifact | SHA-256 |
|---|---|
| Companion-R08.apk (debug) | 3d3a417872efd1fbadbd54d7609c1330bbc290bb39aed32d620b25626dd3d009 |
| Rescue-R08.zip (Mac kit) | b4fd4f37d6f5c2e1ab5da13cac447c3bd259e44f47893ae45be8965e12b00fa4 |
| arr-desktop-darwin-arm64 | 01c6fed0bb97bf69817b5dfc1ad4bcbc170eba31bae520c12cf9ce0fa3e1b665 |
| arr-r07-sim-darwin-arm64 | e2c3b9ff7d29605bafd0d964de0c5530a68eab04f406af4b0c16ca95acf82491 |
| arrcore.aar (gomobile) | 582094f68c212e2a47695b67b0a2eeed4e3d418de76d7d11fd983012e456e43f |
| APK signing certificate (session debug key, same as R0.7) | ef1f1ebb5fa313279bbf777a3c3e2155b5b3c6b6bb36c2f46f4f31fe06349797 |

Package `com.androidrescue.remote.companion.r07` (unchanged so it upgrades R0.7 in place, D-63), version code 8, 0.8.0-proto-debug, minimum API 31, target 36, arm64-v8a and x86_64, 16 KiB aligned, APK signature scheme v2 verified. The release variant was built with a throwaway key only to inspect its manifest; `aapt2` shows none of the boot permission, UnifiedPush receiver, raise service, check-in job or distributor queries in it. It is not delivered. No signing key is archived.

The Mac kit's internal SHA256SUMS covers 7 files. A clean extraction verified every digest, byte-identity of the APK with the standalone APK, Mach-O arm64 headers and bash syntax. Gatekeeper, Swift compilation and execution need a Mac.

Pinned research sources: AOSP [frameworks/base @1cdfff5](https://github.com/aosp-mirror/platform_frameworks_base/tree/1cdfff555f4a21f71ccc978290e2e212e2f8b168); UnifiedPush [android.md @eaa0fc5](https://github.com/UnifiedPush/specifications/blob/eaa0fc50c3dd37c4937da1161abeaf2d50f96760/specifications/android.md) (2025-05-06); RFC 8291 vector [webpush-encryption @ffc7521](https://github.com/webpush-wg/webpush-encryption/tree/ffc7521ea77ff38e4da6a64e1882f5499615cf05) (2017-08-30); ntfy [publish.md @d161f29](https://github.com/binwiederhier/ntfy/blob/d161f291be8e4bba71e7e99726b343ef633018a0/docs/publish.md) (2026-12-20), [config.md @cf43366](https://github.com/binwiederhier/ntfy/blob/cf43366c70c33e63ef145a9478cef8b8929605de/docs/config.md) (2026-12-27), [terms.md @668bd34](https://github.com/binwiederhier/ntfy/blob/668bd3434917a168832fd9dcb4a3e74c265ee3eb/docs/terms.md) (2026-12-14); pion transport [v5.1.7](https://github.com/pion/transport/tree/7d39e845ac9c31ffb0460c5a93fb491c5b0c7c9b) (vnet IPv6 UDP supported, TCP not).

## Toolchain

As R0.7: Go 1.26.12, gomobile v0.0.0-20260821151724-5c0595f4cdbb, Corretto JDK 21, SDK platform and build tools 36, NDK 27.2.12479018, Gradle 8.14.9 wrapper, Node 24.24.0, Playwright Chromium 1232, open-source ntfy server v2.39.0 at `052c966959cb0706943aed8359a0e627c2535d3e` built with `-tags noserver_webapp,nofirebase,nopayments`. No new third-party Go or Android dependency: port mapping, RFC 8291 and the UnifiedPush connector use the standard library and framework APIs.

## Rerun from companion-r03

```bash
set -eu
( cd core && go vet ./... && go test -short ./... && go test -race -short ./... )
# ntfy with ntfy.sh's published message and attachment limits
mkdir -p /tmp/ntfy-att
ntfy serve --listen-http 127.0.0.1:18080 --base-url http://127.0.0.1:18080 \
  --visitor-message-daily-limit 250 --message-size-limit 4k --cache-duration 12h --cache-file /tmp/ntfy-att/cache.db \
  --attachment-cache-dir /tmp/ntfy-att/files --attachment-file-size-limit 2M --attachment-expiry-duration 3h \
  --visitor-attachment-total-size-limit 20M --visitor-attachment-daily-bandwidth-limit 200M &
( cd core && ARR_DIAG=1 go test -count=1 -run TestDiagnoseCells -v ./internal/netsim )
( cd core && ARR_R07_OUT=/tmp/r08.csv go test -count=1 -timeout 45m -run 'TestR08Matrix|TestR07Resilience|TestR08MapperCandidates|TestR08UDPBlockedOverTCP|TestR08Fallback|TestR08TimeToFirstFile|TestR08ForgetOutlivesCache' -v ./internal/e2e )
( cd core && ARR_NTFY_URL=http://127.0.0.1:18080 go test -run TestRealNtfy -v ./internal/rendezvous )
( cd core && ARR_R07_MAILBOX=http://127.0.0.1:18080 go test -run 'TestR07RealNtfyServer|TestR07CheckInCost|TestR08RealNtfyFallback' -v ./internal/e2e )
( cd core && go build -o /tmp/arr-desktop ./cmd/arr-desktop && go build -o /tmp/arr-r07-sim ./cmd/arr-r07-sim )
bash acceptance/r08/rehearse-host-r08.sh /tmp/arr-desktop /tmp/arr-r07-sim "$(command -v ntfy)" /tmp/r08-rehearsal
node acceptance/r08/desktop-gallery.mjs /tmp/arr-r07-sim /tmp/desktop-gallery
( cd android && . scripts/env.sh && scripts/build-core-aar.sh ../core companion/libs/arrcore.aar && \
  ./gradlew :companion:testDebugUnitTest --rerun :companion:lintDebug :companion:assembleDebug \
            :companion:checkDebugManifestPolicy :companion:checkReleaseManifestPolicy )
for c in arr-desktop arr-r07-sim; do (cd core && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o /tmp/$c-darwin-arm64 ./cmd/$c); done
bash acceptance/r08/package-r08.sh android/companion/build/outputs/apk/debug/companion-debug.apk /tmp/arr-desktop-darwin-arm64 /tmp/arr-r07-sim-darwin-arm64 /tmp/delivery
```

Run the real-ntfy groups at least a few minutes apart, or restart the server between them: back-to-back groups from one address use up the 60-request burst (see [connectivity](CONNECTIVITY.md#measured-and-estimated-cost)). `ARR_R08_MATCH` and `ARR_R08_PROFILE` select matrix cells. `checkReleaseManifestPolicy` needs a release signing config (`ARR_KEYSTORE` and friends); any throwaway key works. `--rerun` is needed because Gradle otherwise reuses cached render results. Renders show clock-derived dates, so a rerun differs in those strings only. Verify this record from within the directory with `shasum -a 256 -c SHA256SUMS`.
