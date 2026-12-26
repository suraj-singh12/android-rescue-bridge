# Build and delivery provenance

[Evidence index](README.md) · [Qualification](QUALIFICATION.md) · [Archive checksums](SHA256SUMS)

## What was evaluated

On 26 December 2026 the R0.5 work was built in the working tree based on `2bb79e0401034b3ac25a6ad559ce8535b8122062` and committed as [7f04cad](https://github.com/suraj-singh12/android-rescue-bridge/commit/7f04cad97dd19d7a33c03dadd1c2ebcc95ec9554) for [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84). The artifacts predate the commit. This record identifies the delivered files and source snapshot without claiming a reproducible binary rebuild from a clean checkout.

| Component | Recorded environment or result |
| --- | --- |
| Host | Linux x86_64, OpenJDK 21.0.13, Gradle 8.14.9, Android Gradle plugin 8.13.2 |
| Android | API 31 minimum, compile and target 36, build tools 36.0.0, NDK 27.2.12479018 |
| Companion | Version code 5, debug ID `com.androidrescue.remote.companion.debug`, version `0.5.0-proto-debug` |
| Mobile binding | Go 1.26.12, gomobile `v0.0.0-20260821151724-5c0595f4cdbb`, Android API 31 |
| Native library | arm64-v8a 10,918,544 bytes and x86_64 11,800,624 bytes, ELF LOAD alignment 0x4000 on both |
| Host tests | JUnit 4.13.2, Robolectric 4.18.1, API 36 native graphics, API 31 notification fallback |
| Local relay | Node 24.22.3, Wrangler 4.177.0, Miniflare 5.20261217.1, workerd 1.20261217.1 |
| Mac kit | Darwin arm64 cross-build of unchanged Go source with CGO disabled, trimpath and stripped symbols. The old executable was unavailable. Its [R0.4 digest](../preserved-evidence-r04/ORIGINAL-SHA256SUMS) differs. No macOS execution. |

## Build history

1. The first Gradle invocation ran before the real AAR existed. The [binding script](../android/scripts/build-core-aar.sh) then produced both native libraries. The Go toolchain download was checksum checked.
2. Debug assembly, tests, lint and manifest checks ran against the real binding. The final debug invocation succeeded in 2m 42s. The APK passed signature v2 verification and 16 KB zip alignment. The kit copy matched the standalone APK.
3. The combined build exhausted the JVM code cache during R8. A fresh JVM with `-XX:ReservedCodeCacheSize=512m` completed the minified test-key release assembly and debug lint in 44s. The release signature verified. Neither variant is a published release.
4. The Mac kit passed ZIP integrity and internal file checksums on Linux. The desktop executable was identified as Mach-O arm64. The [acceptance script](../acceptance/accept-mac.sh) and [shared checks](../acceptance/lib.sh) require the private kit on an Apple-silicon Mac.

For an independent build use the [Android build guide](../android/README.md), [Gradle configuration](../android/companion/build.gradle) and [build script](../android/scripts/build-apk.sh). Use the real companion core and a new disposable test key. The [design record](DESIGN.md) gives the gallery command. Never replace these snapshots with a later rerun.

## Original artifact SHA-256

The following are historical identifiers. The private delivery, signed packages, binaries, sources ZIP and patch are excluded from this archive. The gallery ZIP is expanded into individual assets. The overview and the original three documents are also identifiable by their delivery digests. The [original handoff](../docs/HANDOFF_R05.md) records the owner delivery. Use the separate archive manifest to verify this directory.

~~~
5e878cf8f6f225276593c3ae8af6a9ca61020273d17e05f83ee98dbf3d711ab5  arr-companion-0.5.0-proto-debug.apk
4a9be23303bd8b65d72d0324680b598f3dd06477ca279b36c54a70fe450c1baf  R05-Android-gallery.zip
e8f2f1b7fed9dc69c5f9f3bb18cfe3e43570e431c55fba26833b0d75776c6a7e  R05-Mac-acceptance.zip
0b3b24c8677c7a5fb09d7213f5ff3caeb461ff6cfaa46e983f516491bfb289be  R05-source.zip
ef75f9d45cd2f1d1dad563f40156574091c275e710b64d01515d273aaf763370  R05-overview.jpg
1bdfef4cad8660c2b2000ffc87d1652dbf758617b3f70eb0be7b852c833d9781  R05.patch
353c351c6c1379d007437c75b077837de49c671d0f2ac8532f6e861983166a2b  DESIGN_R05.md
3b39ca742937c713a59c968258e7c1678c378c671fd70df395ff264a44e5a5a0  HANDOFF_R05.md
9049199c8aa42ebf1923cb6ed521576509a3c5ee425d94d87200331bad305056  PHYSICAL_ACCEPTANCE.md
f9a9b215b551912f01671b427274f149225fbb4f2c6aa1d3b135dee43fe81b8d  arr-desktop-darwin-arm64
e847c1df44f9f81e73a42eaf5b76d06885b13222687a9ee5e71fba2eccfeedef  arrcore.aar
807dced1ed089f9af3941139080d3c04d1d0afbd938e7219f0289b3ff27c1b6d  companion-release.apk
~~~
