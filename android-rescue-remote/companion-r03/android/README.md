# Android Rescue Remote R0.3: Companion app shell

This directory holds the installable Android Companion app (Java only, plain framework
APIs, no AndroidX at runtime) and its build and test pipeline. The Go networking core is
built separately against `../spec/mobile_api.go`. A **stub** core (`core-stub/`) fills in
until then.

Synthetic data only. No accounts, no store uploads. The release APK is signed with a
**public TEST-ONLY key** (`signing/README.md`).

## Layout

```
android/
  scripts/env.sh              JAVA_HOME, ANDROID_HOME, NDK, GRADLE_USER_HOME, GOBIN, …
  scripts/build-core-aar.sh   gomobile bind <go-module> -> <out.aar> (prints ABIs, size, alignment)
  scripts/build-apk.sh        one command: policy check, tests, lint, release + debug, verify, out/
  scripts/build-syncthing.sh  R0.12: Syncthing v2.2.0 from the official source tarball -> build/syncthing-native/<abi>/
                              libsyncthingnative.so (debug variant only; pinned in syncthing-engine.sha256)
  core-stub/                  stub Go module example.invalid/arrcore-stub, package mobile
  companion/                  the app module (com.androidrescue.remote.companion)
    libs/arrcore.aar          gomobile AAR (stub now; replace with the real core)
    src/main/…                app sources
    src/debug/res/xml/        debug-only network_security_config (loopback ws://)
    src/test/…                JVM and Robolectric tests (FakeCore, FakeDocumentsProvider)
  signing/                    TEST-ONLY keystore and its documented password
  docs/ANDROID_TEST_ENV.md    what ran here and what did not (emulator check output)
  docs/CORE_INTEGRATION.md    generated Java API and contract notes for the core engineer
  out/                        APKs, SHA256SUMS, reports, logs (generated)
```

## Commands (run from `/projects/sandbox/r03/android/`)

```sh
# 0. one-time: NDK for gomobile (sdkmanager only works with these env vars)
. scripts/env.sh
sdkmanager --install "ndk;27.2.12479018"

# 1. build the core AAR (stub shown; pass the real core module dir later)
scripts/build-core-aar.sh core-stub companion/libs/arrcore.aar

# 1b. R0.12: the built-in synchronisation engine (about 1 minute per ABI; reproducible).
#     Download syncthing-source-v2.2.0.tar.gz from the v2.2.0 GitHub release first.
scripts/build-syncthing.sh syncthing-source-v2.2.0.tar.gz "$PWD/companion/build/syncthing-native"

# 2. everything else in one go: policy checks, unit tests, lint, assembleRelease, assembleDebug,
#    apksigner/aapt2/zipalign verification, copies into out/
scripts/build-apk.sh                       # uses companion/libs/arrcore.aar
scripts/build-apk.sh /path/to/core.aar     # or copy a prebuilt AAR in first
scripts/build-apk.sh /path/to/core-module  # or build the AAR from a Go module first

# individual steps
. scripts/env.sh
./gradlew :companion:testDebugUnitTest      # JVM + Robolectric tests
./gradlew :companion:lint                   # report: companion/build/reports/lint-results-debug.html
./gradlew :companion:checkReleaseManifestPolicy
./gradlew :companion:assembleRelease :companion:assembleDebug
(cd core-stub && go test ./...)             # stub behaviour + signature check against ../spec
```

`scripts/env.sh` must be sourced, because `HOME` is read-only in this sandbox. It sets
`GRADLE_USER_HOME=/projects/sandbox/r03/.gradle` and
`ANDROID_USER_HOME=/projects/sandbox/r03/.android`. Robolectric downloads its
android-all jars into `$GRADLE_USER_HOME/robolectric-m2` (set via `maven.repo.local`).

Outputs:

- `out/apk/arr-companion-<versionName>-release-TESTKEY.apk` (R0.4: `0.4.0-proto`), R8-minified and signed with the test key (v3 scheme).
- `out/apk/arr-companion-<versionName>-debug.apk`, with applicationId `com.androidrescue.remote.companion.debug`. This is the APK used for physical acceptance before a relay is deployed.
- `out/apk/SHA256SUMS` and `out/apk-verification.txt` (apksigner, badging, zipalign, native libs).
- `out/reports/tests/` (HTML and XML), `out/reports/lint/`, `out/reports/manifest-policy/`, `out/reports/r8-mapping-release.txt`.
- `out/logs/`, which holds every build, test and check log, including `emulator-accel-check.log`.

## What the app does

- **MainActivity.** "Add folder" opens `ACTION_OPEN_DOCUMENT_TREE` and can be repeated. The
  scope name is the tree's display name, de-duplicated as `DCIM`, `DCIM (2)`. The app does
  **not** call `takePersistableUriPermission`, so access ends with the process. Other controls:
  - session length of 15, 30 or 60 min,
  - optional relay URL (empty by default; no relay is deployed) and optional relay token,
  - "Start sharing" (refused until notifications are allowed; see below).

  While sharing, the screen shows a large red "Stop sharing" button, a countdown, the
  state and path (direct p2p or via relay), bytes served, the last file, an activity log,
  and the invite with Copy (marked sensitive on Android 13+) and Share (`ACTION_SEND text/plain`).
- **Approval.** `Listener.onApprovalRequest` triggers two things: a high-importance
  notification that opens `ApprovalActivity`, and the activity itself if the app is in front.
  The activity shows the computer name, the computer key, and the code in 56 sp. "Allow"
  stays disabled until "The helper read me this same code" is ticked. "Deny" is always
  enabled. The activity closes itself when the core moves on (any `state` event or `ended`).
- **CompanionSessionService.**
  - Foreground service of type `dataSync`, `exported=false`, `START_NOT_STICKY`.
  - Ongoing notification with a count-down chronometer to expiry, the state text, and a
    "Stop sharing" action (immutable PendingIntent). Android 14+ lets users dismiss FGS
    notifications, so the deleteIntent re-posts it.
  - Stop calls `Session.stop()`, then `stopForeground(REMOVE)` and `stopSelf()`. The same
    happens when the core reports `ended`, when `onTimeout(int,int)` fires on Android 15+,
    when the owner swipes the app away from Recents, and at the app's own expiry watchdog
    (5 s after `ExpiresAtUnixMs`).
  - A default-network callback, registered only while sharing, calls
    `Session.networkChanged()` with a 300 ms debounce.
- **SafFileSource.** It resolves the scope to its tree URI, then walks the path one segment
  at a time with `buildChildDocumentsUriUsingTree` and a query of
  ID/name/MIME/size/last-modified. It rejects `..`, `.`, empty segments, `\`, NUL and names
  with `/`. Listings are sorted, and names that cannot be addressed are left out. `openFd`
  is `openFileDescriptor(uri,"r").detachFd()`. The pure-Java parts are `PathValidator`,
  `Entry` (JSON) and `ScopeNames`.
- **CoreBridge.** `core/CoreBridge` and friends wrap the generated
  `com.androidrescue.core.mobile.{Mobile,Session,FileSource,Listener}`. Only
  `GomobileCoreBridge` touches the AAR. Tests install `FakeCore` with `Core.setForTesting`.

## Permissions and hardening

Merged manifest, enforced by the Gradle task `check<Variant>ManifestPolicy`, which runs with
`check` and `assemble*`:

- **Granted:** `INTERNET`, `ACCESS_NETWORK_STATE`, `FOREGROUND_SERVICE`,
  `FOREGROUND_SERVICE_DATA_SYNC`, `POST_NOTIFICATIONS`. Nothing else.
- **Fails the build if present:**
  - permissions for boot, storage and media (`RECEIVE_BOOT_COMPLETED`, `READ/WRITE/MANAGE_EXTERNAL_STORAGE`, `READ_MEDIA_*`, `ACCESS_MEDIA_LOCATION`),
  - accessibility, `SYSTEM_ALERT_WINDOW`, full-screen intents, wake locks, `QUERY_ALL_PACKAGES`, `REQUEST_INSTALL_PACKAGES`,
  - any broadcast receiver, any exported service or service with an intent filter, any BOOT_COMPLETED action.
- **Must be set:** `allowBackup="false"`, `dataExtractionRules` that exclude everything,
  `usesCleartextTraffic="false"`, `networkSecurityConfig`. The app does not use ADB, a shell,
  root, accessibility, or any auto-start.

**Notifications.** On Android 13+ the app requests `POST_NOTIFICATIONS` at runtime when the
owner taps Start. On Android 12/12L it checks `areNotificationsEnabled()`. Sharing does not
start without notifications, so the owner can always see it and stop it.

**Cleartext / network security config.**
- `src/main/res/xml/network_security_config.xml`, used for release: no cleartext anywhere,
  system CAs only.
- `src/debug/res/xml/network_security_config.xml`, debug only: additionally allows cleartext
  to `127.0.0.1` and `10.0.2.2` (the emulator host), so a local relay can be tested over
  `ws://`. `SessionConfig` accepts `ws://` only for those two hosts and only in debug builds.

This policy binds Java networking only. Sockets opened by the Go core do not consult it, so
the core must enforce `wss://` itself.

**16 KB pages.** `libgojni.so` is linked with `-z max-page-size=16384`. The build script
checks its alignment, and `zipalign -c -P 16` passes on both APKs.

## Status

See `docs/ANDROID_TEST_ENV.md`. Everything was built and tested on the host, but nothing
ran on a device or emulator: there is no KVM, and the CPU exposes no vmx/svm. The
manual checklist there covers the on-device steps.
