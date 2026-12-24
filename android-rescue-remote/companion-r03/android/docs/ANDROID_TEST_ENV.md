# Android test environment: what ran and what did not (R0.3 Companion shell)

> **R0.4:** same host limits (no device, no KVM). The core is built with Go 1.26.12. Unit tests are 46 per variant; lint is clean. Results and the APK hashes are in `../../docs/QUALIFICATION_R04.md`. The tables below are R0.3's.

Host: Linux x86_64 sandbox, "Intel CPU | Inside a VM", no `/dev/kvm`, no vmx/svm
CPU flags, 30 GB RAM, no physical device attached. Captured 2026-12-24.

## Tool versions

| Tool | Version |
|---|---|
| JDK | Amazon Corretto 21.0.13.1 (`/root/.local/share/mise/installs/java/corretto-21`) |
| Gradle | 8.14.9 (wrapper `gradle/wrapper`, same as the mise `gradle`) |
| Android Gradle Plugin | 8.13.2 (lint 31.13.2) |
| compileSdk / targetSdk / minSdk | 36 / 36 / 31 |
| SDK platform | android-36 rev 2; build-tools 36.0.0; platform-tools 37.0.3; cmdline-tools 19.0 |
| NDK | 27.2.12479018 (r27c), installed with sdkmanager |
| Go | 1.25.1 (`GOTOOLCHAIN=local`) |
| gomobile / gobind | golang.org/x/mobile v0.0.0-20260821151724-5c0595f4cdbb (last commit that builds with Go 1.25) |
| Robolectric | 4.18.1; android-all-instrumented 16-robolectric-13921718-2-i7 (SDK 36) and 12-robolectric-7732740-i7 (SDK 31) |
| JUnit | 4.13.2 |
| Emulator | 37.3.10 (installed, cannot run here, see below) |

## Executed successfully

| What | Evidence |
|---|---|
| Stub core: `go vet`, `go test`, including `TestMatchesSpec`, which parses `r03/spec/mobile_api.go` and fails if any exported signature differs | `out/logs/core-stub-go-test.log` |
| `gomobile bind` of the stub (arm64-v8a and x86_64, API 31, 16 KB-aligned) | `out/logs/build-core-aar-stub.log`, `companion/libs/arrcore.aar` |
| Generated Java API dump (`javap`) | `out/logs/gomobile-java-api.txt` |
| `assembleDebug` and `assembleRelease` (R8 and resource shrinking, test-key signing) | `out/logs/gradle-build.log`, `out/apk/` |
| Unit tests on debug and release variants: 43 tests each, 0 failures. JVM tests: PathValidator, Entry JSON, ScopeNames, SessionConfig. Robolectric tests with a fake CoreBridge: service, approval, MainActivity, SafFileSource against a fake DocumentsProvider | `out/reports/tests/` (HTML) and `out/reports/tests/xml/` |
| Lint (debug and release): "No issues found" | `out/reports/lint/lint-results-{debug,release}.{html,txt,xml}` |
| Merged-manifest policy check (Gradle task `check<Variant>ManifestPolicy`): PASS for debug and release | `out/reports/manifest-policy/` |
| Negative test of the policy check: adding RECEIVE_BOOT_COMPLETED and READ_EXTERNAL_STORAGE made the build fail as expected; the manifest was restored afterwards | `out/logs/manifest-policy-negative-test.log` |
| `apksigner verify --print-certs`, `aapt2 dump badging`, `zipalign -c -P 16`, `apkanalyzer dex packages` (R8 kept the gomobile classes) | `out/apk-verification.txt` |
| `emulator -accel-check` | `out/logs/emulator-accel-check.log` |

## Not executed, and why

There is no device and no runnable emulator, so nothing ran on Android itself. In particular:

- **Native core loading.** `System.loadLibrary("gojni")` and real JNI calls into Go.
  Robolectric runs on the host JVM and cannot load an Android `.so`, so all
  Robolectric tests use `FakeCore`.
- **`ParcelFileDescriptor.detachFd()`.** It needs libcore internals that are missing on the
  host (`NoSuchMethodError FileDescriptor.getOwnerId$`). The tests cover
  `SafFileSource.openReadOnly()` (resolve and open read-only, then read the content).
  `openFd()` is exactly `openReadOnly(..).detachFd()`.
- **Real SAF providers.** The ExternalStorage, Downloads, Drive and Photos providers were
  not exercised, and neither was the `ACTION_OPEN_DOCUMENT_TREE` picker UI. Robolectric
  routes `ContentResolver.query` straight to the fake provider and skips the URI-permission
  checks. On a device, the tree grant comes from the picker result and is not persisted.
- **Platform foreground-service behaviour.** Not observed: whether users can dismiss the
  FGS notification on Android 14+ (the app re-posts it from its deleteIntent), the real
  `onTimeout(int,int)` dataSync limit on Android 15+, `ForegroundServiceStartNotAllowedException`
  paths, and the POST_NOTIFICATIONS system dialog. These are covered by Robolectric shadows,
  not by the real system.
- **Network callbacks on real Wi-Fi/cellular changes**, and anything involving the real
  networking core (P2P, relay, STUN).

### Emulator feasibility (exact output)

```
$ ls -l /dev/kvm
ls: cannot access '/dev/kvm': No such file or directory
$ grep -cE 'vmx|svm' /proc/cpuinfo
0
$ emulator -version
/projects/sandbox/r03/android-sdk/emulator/qemu/linux-x86_64/qemu-system-x86_64: error while loading shared libraries: libpulse.so.0: cannot open shared object file: No such file or directory
$ emulator -accel-check
accel:
3
KVM requires a CPU that supports vmx or svm
accel
exit=3
$ emulator-check cpu-info
cpu-info:
138
Intel CPU|Inside a VM|64-bit CPU|
cpu-info
```

Conclusion: `-accel-check` points to no usable acceleration path. The CPU exposes no
vmx/svm, so nested KVM is impossible even if `/dev/kvm` were passed in. Emulator 37.x
requires hardware acceleration for x86_64 guests. It does not run arm64 system images on
an x86_64 host. Its qemu binary is also missing `libpulse.so.0` here. For these reasons no
system image (several GB) was downloaded.

## Manual device checklist (to run on a real Android 12–16 phone)

1. Install the debug APK with `adb install out/apk/arr-companion-0.3.0-proto-debug.apk`
   (adb is only used by the developer, never by the app). Grant notifications. Add two
   folders that share a name (expect `DCIM` and `DCIM (2)`). Start a 15 min session with
   the "Demo" box ticked.
2. Expected: an ongoing notification with a countdown and a "Stop sharing" action, and the
   invite shown in the app. After about 2 s, a heads-up "Helper wants to connect" appears
   and the approval dialog opens with code `557 059`. Allow stays disabled until the box is
   ticked.
3. After Allow, the stub lists the first folder, opens its first file through `OpenFd`,
   reads it, and the app shows "Served: N bytes". This is the end-to-end check of
   `SafFileSource` plus `detachFd` plus JNI.
4. Toggle Wi-Fi or airplane mode and expect the log line "network changed (stub …)". Then
   press Stop in the notification: the notification disappears and the app shows
   "Sharing ended: stopped".
5. On Android 14+, swipe the ongoing notification away; it should reappear.
6. On a device with 16 KB pages (Android 15+, developer option), check that the app starts
   and loads `libgojni.so`.

## Build results (final run of `scripts/build-apk.sh`, stub core)

| APK | Size (bytes) | SHA-256 | Signer |
|---|---|---|---|
| `out/apk/arr-companion-0.3.0-proto-release-TESTKEY.apk` | 5,101,175 | `5050e011c64afe4423543bcf12f52e287a93303bc1b738de35bc3ab673f78211` | CN=Android Rescue Companion TEST ONLY, O=R0.3 prototype; cert SHA-256 `cb1180b89a0b0d1364d6c58d85d6a314128a46f9dae74a0729010a5caf0e5353`; v3 scheme (AGP omits v1/v2 because minSdk is 31) |
| `out/apk/arr-companion-0.3.0-proto-debug.apk` | 5,151,158 | `382e8e953eed13dca37c12aacfc33dbdd35be4e4c8d7295fbcb74ed9833b78cf` | Android Debug key (`/projects/sandbox/r03/.android/debug.keystore`); cert SHA-256 `cd13377948463b906f392679d013c671e8c9781b35a58bc88f805a2c00af7cb2` |

Badging for both APKs: minSdk 31, targetSdk 36, compileSdk 36, native-code
`arm64-v8a` and `x86_64`. Permissions: INTERNET, ACCESS_NETWORK_STATE, FOREGROUND_SERVICE,
FOREGROUND_SERVICE_DATA_SYNC, POST_NOTIFICATIONS. `libgojni.so` is stored uncompressed and
16 KB-aligned. Almost all of the size is the two `libgojni.so` files (2.46 MB and 2.58 MB)
from the stub; the real Pion-based core will be much larger.

Stub AAR: 2,089,629 bytes, built with `-extldflags=-Wl,-z,max-page-size=16384`.
The SHA-256 is printed in `out/logs/build-core-aar-stub.log`.
