# Corresponding source for the Syncthing engine in Companion R0.12

Companion's debug APKs (`Companion-R012.apk`, `Companion-R012-arm64-v8a.apk`, `Companion-R012-x86_64.apk`) contain Syncthing v2.2.0, licensed under the Mozilla Public License 2.0 ([text](LICENSE-Syncthing-MPL-2.0.txt)), as `lib/arm64-v8a/libsyncthingnative.so` and `lib/x86_64/libsyncthingnative.so`. The Mac kit contains the official Syncthing v2.2.0 macOS program, unchanged. No Syncthing file is modified.

## Source

| Item | Value |
|---|---|
| Archive | `syncthing-source-v2.2.0.tar.gz`, SHA-256 `52c5d17cb293e491485f284f4148cb9d0379c68c087179d350ee7bbb993b5540` |
| Where | Included in the private R0.12 download set; upstream at <https://github.com/syncthing/syncthing/releases/tag/v2.2.0> (listed in that release's signed `sha256sum.txt.asc`) |
| Upstream commit | `4c7658921531133bfcb7f73679bf4263555d5332` (the commit Syncthing-Fork v2.2.0.2 also builds) |
| Dependencies | Vendored inside the archive (`vendor/`), built with `-mod=vendor` |
| Build script | [`android/scripts/build-syncthing.sh`](../android/scripts/build-syncthing.sh) (in this repository and the download set) |
| Expected output | [`android/scripts/syncthing-engine.sha256`](../android/scripts/syncthing-engine.sha256): arm64-v8a `269df83f…2198`, x86_64 `e88ba58d…8bf2` |

## Rebuild

With Go 1.26.12 and Android NDK 27.2.12479018 (as in [`android/scripts/env.sh`](../android/scripts/env.sh)):

```bash
cd android-rescue-remote/companion-r03/android
. scripts/env.sh
scripts/build-syncthing.sh /path/to/syncthing-source-v2.2.0.tar.gz "$PWD/companion/build/syncthing-native"
sha256sum companion/build/syncthing-native/*/libsyncthingnative.so   # compare with scripts/syncthing-engine.sha256
```

The script checks the archive's SHA-256, runs upstream `build.go` for `android/arm64` and `android/amd64` with the NDK's `android31` clang (cgo SQLite), tag `noupgrade`, the pinned build stamp of the official builds, and `-extldflags=-Wl,-z,max-page-size=16384`. Two clean builds on this host were byte-identical ([engine-build.txt](results/engine-build.txt)). The APK build refuses any other file (`:companion:verifySyncthingEngine`).
