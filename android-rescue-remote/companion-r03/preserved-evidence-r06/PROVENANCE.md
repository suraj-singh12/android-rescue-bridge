# R0.6 · provenance and rerun

Linux amd64, 27 December 2026. Integration base 2bb79e0401034b3ac25a6ad559ce8535b8122062. Stacked on [R0.5](https://github.com/suraj-singh12/android-rescue-bridge/commit/6b3478f310e7572532c9f504c43b16ad503995fb), [implementation](https://github.com/suraj-singh12/android-rescue-bridge/commit/f791e82a2d585ec61bcc368d94b564bc45c78a7d) and [supplemental tests](https://github.com/suraj-singh12/android-rescue-bridge/commit/364fb74cac65f0ea71e403293cd73e0dd9624f31). Host rehearsals and matrix measurements were taken during implementation. Subsequent changes included desktop diagnostics and test assertions. Android was built from the implementation working tree with the real mobile library. Later Go edits were outside its dependency closure. The cross-build was repeated at the implementation commit and matched byte for byte. No release build is asserted.

| Private artifact | SHA-256 |
|---|---|
| Companion-R06.apk | 5bcb900ed79a0fed257d7264dc6bacf035eb28a5b34d508deff23f6df98a8deb |
| Rescue-R06.zip | 071b68cefcf2c698de69e35e9ed9845c409a8a619fdf23ea56d92ca76c7eb4f5 |
| arr-desktop-darwin-arm64 | c82d52d6bf6eb77f11f3e10cc78a08f066a3f436c33780c8eeb21f252947ae6d |
| arrcore.aar | 7e86ccae8a4b64ca3df70fd2af8bbf08471478beee37c308fd21473a77523ff9 |
| APK signing certificate | f4949dfa13644781595707535a6f814223eef644453f61e0f68cae99b12e88a8 |

Package com.androidrescue.remote.companion.debug, code 6, 0.6.0-proto-debug. API 31 minimum, target 36. arm64-v8a and x86_64 ELF alignment 16 KiB. APK signature scheme v2 verified, same debug certificate as available R0.5 delivery. No signing key archived. This is a private test build. A different signing environment can require manual installation review. The kit has an internal 15-file SHA256SUMS. A clean extraction passed all digests, byte comparison to the standalone APK, Mach-O arm64 inspection, shell and Node parsing, npm ci and listener health/start/stop on Linux. Gatekeeper, Swift compilation and executable launch remain Mac checks.

## Rerun from companion-r03

Use Go 1.26.12, gomobile v0.0.0-20260821151724-5c0595f4cdbb, JDK 21, SDK/build tools 36, NDK 27.2.12479018, Gradle 8.14.9 and Node 24.22.3. Existing npm lock pins Wrangler 4.177.0 and Miniflare 5.20261217.1. Set Android paths per android/scripts/env.sh. Use a fresh external scratch directory for raw output. Offline Gradle works only with all dependencies cached.

```bash
set -eu
work=$(mktemp -d)
(cd relay-worker && npm ci --no-audit --no-fund && npm run guard)
(
  cd core
  go vet ./...
  go test -p 2 ./...
  go test -race -p 2 ./...
  ARR_REAL_DELAYS=1 go test -count=1 -parallel 8 -run TestApprovalWindow -v ./internal/e2e
  go build -o "$work/arr-qualify" ./cmd/arr-qualify
  "$work/arr-qualify" --out "$work/sim" --quick --suites nat,resilience --trials 1
  CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$work/mac" ./cmd/arr-desktop
)
bash acceptance/test-runner.sh
bash acceptance/test-proxy.sh
ARR_WORK="$work/host" ARR_BIG_MIB=96 bash acceptance/rehearse-host.sh
(
  cd android
  . scripts/env.sh
  scripts/build-core-aar.sh ../core companion/libs/arrcore.aar
  ./gradlew :companion:testDebugUnitTest :companion:lintDebug :companion:assembleDebug :companion:checkDebugManifestPolicy
)
apk=android/companion/build/outputs/apk/debug/companion-debug.apk
"$ANDROID_HOME/build-tools/36.0.0/apksigner" verify --verbose --print-certs "$apk"
"$ANDROID_HOME/build-tools/36.0.0/zipalign" -c -P 16 4 "$apk"
bash acceptance/package.sh "$apk" "$work/mac" "$work/delivery"
```

The baseline delay test used only the TestApprovalWindow function from the new harness in an isolated R0.5 checkout. The after run used the same elapsed delays. The two additional mobile tests ran with go test -race -v -run 'Test(PersonalMobileWindows|PrivateMobileExchange)$' ./mobile. Do not publish raw sim directories, test keystores, APKs or Mac binaries. The [evidence manifest](SHA256SUMS) covers this preserved set except itself. Verify from within the evidence directory with shasum -a 256 -c SHA256SUMS.
