# R0.5 · owner evaluation handoff

26 December 2026 · Based on experimental/rescue-remote at `2bb79e0401034b3ac25a6ad559ce8535b8122062`. Review branch `redesign/r0.5-companion`. No merge, publication, install, relay deployment or infrastructure spend. Visual acceptance and G1 are pending with the owner.

## What to evaluate

Review the native Android renders and [design notes](DESIGN_R05.md). Use the [Mac acceptance guide](PHYSICAL_ACCEPTANCE.md) in the supplied kit, starting in its acceptance directory with `./accept-mac.sh`. Compare the phone and Mac codes for every request. Record visual feedback and A1–A11 as applicable using synthetic files only. Keep the invitation, relay secrets and private files out of feedback. If any check fails, record the device, Android version, step and symptoms before continuing. Existing internet and quota gates remain closed. See [R0.4 security findings](SECURITY_REVIEW_R04.md).

The debug application ID remains `com.androidrescue.remote.companion.debug`. Version 0.5.0-proto-debug (5) targets API 36 with a minimum of 31. A disposable Android debug key signs the build. Never distribute it. A signature mismatch may require removing the previous test build. The Mac kit uses an arm64 cross-build of the unchanged Go source at the base revision, as the R0.4 archive contains the old digest but no executable. The binary differs from the archived digest. The desktop protocol, phone core, relay and Local were untouched.

## Host evidence

* Linux x86_64, JDK 21, Gradle 8.14.9, SDK 36, Go 1.26.12 (download hash verified), NDK 27.2.12479018. Real gomobile AAR, both arm64-v8a and x86_64 ELF LOAD alignments 0x4000. Debug APK v2 signature, zipalign -P 16 and both merged manifest policies passed. No new permission.
* Android debug and minified test-key release assembled. The initial Gradle run started before the AAR existed. After building the AAR the debug build succeeded. R8 exhausted the host JVM code cache on the first release attempt. A fresh build JVM with `-XX:ReservedCodeCacheSize=512m` succeeded. Debug lint clean after addressing layout and Back warnings. The API 31–32 fallback uses a local GestureBackNavigation suppression because API 33+ registers the platform dispatcher.
* 49 tests passed per variant, including real layout inflation, SAF fixture, UI recreation, service events, privacy and overlay protection. The final removal of a redundant accessibility label retains the address hint. Debug tests were repeated after this edit. Robolectric native graphics on API 36 produced 19 states in five configurations. Phone 390×800 light and dark, compact 320×568 at 150% text, landscape 800×360 and tablet 800×1024. Short screens scroll above fixed controls. The review increased selected duration contrast, reduced unnecessary artwork on short screens and settled the animated check mark before capture. Calculated contrast for sampled text pairs exceeded 4.5:1.
* Go vet and go test ./... passed. Reused R0.4 race and transport evidence for unchanged code. Local relay deployment guard passed. The first concurrent npm run passed 18/25. Five relay tests failed together with WebSocket failures and a relay_disabled response, and two governor timing bounds were exceeded. Repeated affected suites serially. Connection checks passed. The rate-limit burst check also failed in one retry, then passed. Request budget passed in a smaller run and the governor fault test passed when run alone with the other test in 06-fault. Every case has a pass across runs, but this is not a clean full-suite run. Investigate local worker isolation and timing variance separately before relying on concurrency results. No thresholds or relay code changed.
* Shell syntax and kit file checksums checked on Linux. The Mac binary was inspected as Mach-O arm64 only. No KVM, emulator, device, Mac or runtime recording. These renders exclude Android system surfaces. Keyboard, screen reader, picker, gesture navigation, notification shade, network recovery, rotation on hardware and physical transfers need owner acceptance. The simulated state sequence does not test a real helper connection.

## Delivery SHA-256

~~~
5e878cf8f6f225276593c3ae8af6a9ca61020273d17e05f83ee98dbf3d711ab5  arr-companion-0.5.0-proto-debug.apk
4a9be23303bd8b65d72d0324680b598f3dd06477ca279b36c54a70fe450c1baf  R05-Android-gallery.zip
e8f2f1b7fed9dc69c5f9f3bb18cfe3e43570e431c55fba26833b0d75776c6a7e  R05-Mac-acceptance.zip
ef75f9d45cd2f1d1dad563f40156574091c275e710b64d01515d273aaf763370  R05-overview.jpg
f9a9b215b551912f01671b427274f149225fbb4f2c6aa1d3b135dee43fe81b8d  arr-desktop-darwin-arm64
~~~
