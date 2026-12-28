# R0.10 qualification: live recovery and file management

**Host-qualified debug prototype.** Every result below ran on a Linux amd64 host: Go tests with the real phone agent and desktop client over loopback, Robolectric tests of the real Android code against a fake document provider, the desktop page in headless Chromium against a simulated phone, and the Mac kit's own scripts with a shim for `shasum`. **No emulator (no KVM), physical phone, macOS or real-network result exists for R0.10.** Owner acceptance is pending ([guide](../docs/PHYSICAL_ACCEPTANCE_R010.md)).

Evidence classes: **H** host test with real code paths · **R** Robolectric (real Android app code, fake provider, JVM) · **S** simulated phone (real Go agent, simulated owner tap) · **K** kit rehearsal on Linux · **P** physical phone · **M** macOS.

## Capability matrix

| Capability | H | R | S | K | P | M |
|---|---|---|---|---|---|---|
| Read-only live session within authorised folders, no phone tap | ✓ | ✓ | ✓ | ✓ | pending | pending |
| Every change refused in read-only sessions (`read_only`), nothing created | ✓ | — | ✓ | ✓ | pending | — |
| Browse, storage use, filter, bounded search, previews (images, text ≤ 20 MiB) | ✓ | — | ✓ | — | pending | pending |
| Multi-file download with SHA-256 verification, receipts, retry, cancel | ✓ | — | ✓ | ✓ | pending | pending |
| Change request needs the owner (`ask`, never `serve`); shown once; Decline reported | ✓ | ✓ | ✓ | ✓ | pending | — |
| Approval screen: computer, folders, 15/30/60 min; overlay taps filtered | — | ✓ | — | — | pending | — |
| Separate write grants per folder; released on removal; pairing removal releases both | — | ✓ | — | — | pending | — |
| Upload: resume, SHA-256 checked on the phone, collision-safe names, replace to trash | ✓ | ✓ (SAF write path) | ✓ | ✓ | pending | — |
| mkdir, rename, copy, move (native or copy + verify + delete), trash, restore from trash | ✓ | ✓ | ✓ | ✓ | pending | — |
| Unsafe names, traversal, reserved names, trash protection, scope root protection | ✓ | ✓ | ✓ | ✓ | pending | — |
| Storage provider renames a clashing name silently → undone, reported as taken | — | ✓ | — | — | pending | — |
| Insufficient storage refused before data is sent (32 MiB margin) | ✓ | — | — | — | pending | — |
| Approval end stops changes while reading continues; revocation ends an upload in progress | ✓ | — | — | — | pending (`manage-stop`) | — |
| Concurrent clients and 300–1,000 small uploads never overwrite each other | ✓ | — | ✓ | — | pending | — |
| Visible notification and Stop during a change window; history without file names | — | ✓ | — | — | pending | — |
| R0.10 updates R0.9 in place (same package and certificate) | ✓ (apksigner) | — | — | — | pending (`install`) | — |
| Background check-in, restart and first unlock | inherited R0.7/R0.8 | ✓ | ✓ | — | pending (`reboot`) | — |
| Syncthing interoperability (optional, R0.9) | ✓ (real Syncthing) | — | — | ✓ (R0.9 rehearsal) | pending | pending |

## Results

| Check | Result | Record |
|---|---|---|
| Go `vet` | clean | [vet.txt](results/vet.txt) |
| Go tests, all packages (`-short`) | all `ok` | [go-packages.txt](results/go-packages.txt) |
| Go race detector, all packages | all `ok`, no race | [race-packages.txt](results/race-packages.txt) |
| R0.10 Go tests | 18 pass: 8 protocol (`internal/e2e`), 5 desktop app (`internal/deskapp`), 2 phone naming, 2 mobile, plus the updated `TestScopeConfinementAndReadOnly` | [go-r010.tsv](results/go-r010.tsv), [r010.csv](results/r010.csv) |
| Android unit tests (Robolectric) | 84 pass, 0 fail; 13 new (`SafFileManagerTest` 5, `ManageTest` 4, `ManageActivityTest` 4); gallery renders 4 new screens in 5 configurations | [android.tsv](results/android.tsv) |
| Android lint | no issues | [android-lint.txt](results/android-lint.txt) |
| Manifest policy, debug and release | PASS; permissions unchanged from R0.9 (no storage, accessibility or all-files permission) | [debug](results/android-policy-debug.txt), [release](results/android-policy-release.txt) |
| APK | 24.31 MB (R0.9: 23.50 MB, +0.81 MB); v2-signed with the R0.9 certificate `4f160394…61b1`; 16 KB aligned; package `.r09`, version code 10 | [apk-verification.txt](results/apk-verification.txt) |
| Kit rehearsal (Linux) | 19 of 19 | [rehearsal-r010-kit.txt](results/rehearsal-r010-kit.txt) |
| R0.8 and R0.9 kit regressions | 9 of 9, 14 of 14 | [r08](results/rehearsal-r08-regression.txt), [r09](results/rehearsal-r09-regression.txt) |
| Desktop captures | 19; 0 unnamed controls; upload and change requests without the token, from another origin or with a foreign Host header all refused (403); trash kept on the phone | [capture log](results/desktop-capture.txt), [gallery](gallery/desktop/README.md) |

## Measurements (host simulation, loopback)

From [bench-r010.csv](results/bench-r010.csv), produced by [`bench/r010/bench.py`](../bench/r010/bench.py) with the kit's own command lines, the simulated phone and a real ntfy mailbox on loopback. Loopback hides network limits; these numbers show overhead, not Wi-Fi or mobile speed.

| Measure | Live recovery (`live-test`) | File management (`manage-test`) |
|---|---|---|
| Workload | browse 4 folders, 16 files; download 15 files, 22 MB | 256 MiB upload + read-back, 1,000 small uploads, 12 change operations |
| Speed | download 168.8 MB/s | upload 180.5 MB/s; 1,000 small uploads in 1.6 s |
| Mac process CPU, peak memory | 0.32 s, 20.7 MiB | 11.0 s, 21.4 MiB |
| Simulated phone process CPU, peak memory | 0.30 s, 19.2 MiB | 8.49 s, 20.3 MiB (includes hashing every upload twice) |
| Wall time | 0.28 s after the request | 8.2 s |

Upload resume: an upload cut at 9 MiB of 24 MiB resumed from 9 MiB ([r010.csv](results/r010.csv)). 300 small uploads over two connections: 318 ms.

**Setup actions (counted from the app):** live recovery needs no phone action per session once ongoing recovery is on (R0.7 setup). File management needs, once, 6 taps to open a folder for changes (Changes from my Mac → Choose a folder for changes → Download → ARR-R07-Test → Use this folder → Allow), and per session 2 taps (the notification, Allow changes; the duration is optional). On the Mac: 1 click (Open files or Manage files…).

**Dependencies:** none added ([notices](NOTICES.md)).

## Defects found and fixed during R0.10

| Defect | Found by | Fix |
|---|---|---|
| The approval screen would crash on open (layout lacked the `root` and `scroll` ids its window-inset code needs) | `ManageActivityTest` | ids added; screen rendered in 5 configurations |
| Clearing file-management folders released the read grant of a folder also shared for recovery; removing the pairing left write grants behind | review while writing `ManageTest` | release keeps a shared read grant; pairing removal releases read and write |
| Replace did not report where the old file went; replacing a folder by a file was possible | desktop test | trash path returned; folder replace refused (`exists`) |
| Trash folders made in the same second were named `09.32 (1).03` (the time read as an extension) | kit command line | folder names get the number at the end; regression tests |
| The trash folder itself could be moved away | security review | refused (`protected`); restore by moving items out still works (`TestR010TrashIsProtectedAndRestorable`) |
| Cancelling a running transfer and retrying it at once could mark the retry failed | desktop test | cancel of a running transfer settles in the worker |
| A request made right after closing a session got the closing session back | kit rehearsal ("owner declines") | closed sessions are skipped |
| A file-management job waited forever after its one window | review | ends after one window, tells the phone; never re-asks by itself |
| Listing not refreshed after uploads; dates shown as "Invalid Date" (nanoseconds) | desktop captures | refresh after finished uploads; conversion |
| Change windows showed "Stop copying" | Android render | "Stop changes now" |
| R0.4's test expected `unsupported` for put and rename | full suite | expects `read_only` for the R0.10 change set; other ops still `unsupported` |
| An unescaped apostrophe broke the Android resource build | build | escaped |
| Incremental packaging left the APK at 36.8 MB | size check | clean packaging: 24.31 MB |

## Not run, and why

- **Physical phone and emulator:** no device here and no KVM. The SAF write path ran against a fake provider in Robolectric; real providers (Android's external storage provider, SD cards, cloud document providers) may differ in move support, rename behaviour and free-space reporting.
- **macOS:** the kit's Darwin binaries are cross-compiled; Gatekeeper, the Keychain helpers (unchanged from R0.9) and Finder double-click were not exercised here.
- **Real networks:** all transfers ran on loopback; Wi-Fi, mobile data, relays and network changes during uploads are covered only by the inherited simulations (download path) and the upload-resume test.
- **Battery and long runs:** not measured for R0.10.
