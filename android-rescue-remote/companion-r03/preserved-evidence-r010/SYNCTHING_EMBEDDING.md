# Embedding Syncthing in Companion: evaluation (R0.10)

**Decision: do not embed** ([D-78](../docs/DECISIONS.md)). Syncthing stays optional, as a separate app on the phone, with the R0.9 Mac-side integration unchanged. Companion's live session covers live recovery and file management without any second app.

## Question

Could Companion run the maintained Syncthing engine itself, so the owner no longer installs Syncthing-Fork?

## Sources (read 28 December 2026)

| Fact | Source |
|---|---|
| The official Syncthing Android app is discontinued and archived (last push 3 Dec 2024) | `github.com/syncthing/syncthing-android` README ("Discontinued") and repository metadata |
| The maintained Android wrapper is Syncthing-Fork, `researchxxl/syncthing-android`, MPL-2.0, last push 27 Dec 2026, v2.2.0.2 released 15 Dec 2026 | GitHub API: repository, licence and releases |
| Syncthing itself is MPL-2.0 | GitHub API licence for `syncthing/syncthing` |
| Syncthing-Fork declares `MANAGE_EXTERNAL_STORAGE` ("required on Android 11 R"), `WRITE_EXTERNAL_STORAGE`, `requestLegacyExternalStorage`, fine, coarse and background location (to read the Wi-Fi name), camera, a `specialUse` foreground service and `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` | `app/src/main/AndroidManifest.xml` at tag `v2.2.0.2` |
| Release sizes: universal APK 63.4 MB; arm64-v8a APK 19.3 MB; `libsyncthingnative.zip` 60.5 MB (SHA-256 `ea30a7d6…76cdd0`) | GitHub release assets of v2.2.0.2 |
| Engine per ABI after unzipping: arm64-v8a 40.9 MB (14.3 MB with gzip -9), x86_64 43.3 MB, armeabi-v7a 39.3 MB, x86 39.4 MB | measured here from the downloaded zip |
| Companion R0.10 debug APK 24.3 MB; Go core `libgojni.so` arm64 11.5 MB, x86_64 12.5 MB (stored uncompressed) | measured here (`unzip -v`) |
| Syncthing resource use on the R0.9 workload (281 MiB): phone-side process 95 MiB peak direct, 137 MiB via relay; Mac 73–74 MiB | [R0.9 ENGINES.md](../preserved-evidence-r09/ENGINES.md) (host simulation) |

`docs.syncthing.net` returned HTTP 403 from this environment in R0.9; only GitHub-hosted primary sources were used.

## Assessment

| Dimension | Finding | Effect |
|---|---|---|
| Storage access | Syncthing reads and writes folders by file path. On Android 11+ that needs all-files access, which is why Syncthing-Fork asks for it. Companion reaches files only through folders the owner picks in Android's chooser (SAF document trees), which have no file path to give Syncthing. | **Blocking.** Companion's manifest policy forbids storage permissions; all-files access would let a compromised Mac-side link reach every file, against least privilege. |
| Compatibility | Syncthing runs as a separate native process with its own config, keys, discovery and relays. Companion's Go core is a gomobile library in the app process. Two Go runtimes, two key systems and two connection stacks would be shipped. | High integration cost; no shared security model. |
| Lifecycle and battery | Syncthing is continuous: it stays connected and rescans. Syncthing-Fork uses a `specialUse` foreground service and asks to ignore battery optimisation. Companion's invariants forbid a resident service, wake locks and exact alarms; it serves only visible, bounded windows. | Conflicts with the invariants; continuous battery use. |
| Memory | 95–137 MiB peak for the phone-side engine on the R0.9 workload, against about 20 MiB for Companion's agent in the R0.10 host benchmark ([bench-r010.csv](results/bench-r010.csv)). | Several times the memory. |
| APK size | +40.9 MB arm64 and +43.3 MB x86_64 uncompressed per ABI shipped (+14 MB per ABI compressed if libraries are compressed). Companion would grow from 24.3 MB to about 108 MB with both ABIs stored as today. | Large. |
| Licence | MPL-2.0 is file-level copyleft; using the unmodified engine is allowed with notices and source offer for MPL files. | Not blocking. |
| Security | The engine brings its own global discovery and relay use. Companion's rule is no new use of public infrastructure (D-72), and relays must not be repurposed. Embedding would also widen what one Companion vulnerability can reach. | Adds attack surface and public-service use. |
| Maintenance | The official Android wrapper was dropped for maintenance and Play reasons. Following Syncthing releases inside Companion would add that burden here. | Ongoing cost with no gain for live recovery. |

## What the owner gets instead

- **One app for live use:** Companion + the Mac app browse, preview, download with verification, and (after the owner allows it) upload, create, rename, copy, move and delete to trash. No other app is needed.
- **Optional extras stay optional:** Syncthing-Fork for continuous copies while both devices are on (R0.9, D-68), and the ntfy app for instant wake (D-80).

## When to revisit

If Syncthing gains a storage abstraction that Android SAF trees can back, or Android exposes SAF trees to native code by path, re-evaluate with the same table. Until then, a single APK would cost least privilege, battery and size.
