# R0.11 qualification: storage access and whole-folder operations

**Host-qualified debug prototype.** Every result ran on a Linux amd64 host: Go tests with the real phone agent and desktop client over loopback, Robolectric tests of the real Android code, the desktop page in headless Chromium against simulated phones, the kit's own scripts with a `shasum` shim, and real Syncthing for the embedding prototype. **No emulator (no KVM here), physical phone, macOS or real-network result exists for R0.11.** Owner acceptance is pending ([guide](../docs/PHYSICAL_ACCEPTANCE_R011.md)).

Evidence classes: **H** host test with real code paths · **R** Robolectric (real Android code, JVM) · **S** simulated phone (real Go agent, simulated owner tap) · **K** kit rehearsal on Linux · **P** physical phone · **M** macOS.

## Capability matrix (R0.11 additions; R0.6–R0.10 rows in their records)

| Capability | H | R | S | K | P | M |
|---|---|---|---|---|---|---|
| Two storage options; default "Folders I choose" for every install and update | — | ✓ | — | — | pending | — |
| All shared storage only after in-app consent + Android's grant, only in approved windows (≤ 60 min, view-only or changes) | ✓ | ✓ | ✓ | — | pending (`storage-all`) | — |
| `Android/data`, `Android/obb` and other protected locations hidden and refused; folders holding them cannot move | ✓ | — | ✓ | — | pending | — |
| Turning off All files access ends a window within about 2 s | — | ✓ | — | — | pending (`revoke`) | — |
| Restricted variant without All files access; manifest policies for debug, restricted, release | ✓ (policies) | ✓ (manifest sync) | — | — | pending | — |
| Download whole folders: structure, empty folders, every byte verified | ✓ | — | ✓ | ✓ | pending (`quick`) | pending |
| Upload whole folders (empty folders with drag and drop) | ✓ | — | ✓ | ✓ | pending | pending |
| Copy and move folder trees on the phone; merge or keep both; skip, keep both or replace per file | ✓ | — | ✓ | ✓ | pending | — |
| Pause, resume, cancel, retry per folder and per file; overall and per-file progress; receipts | ✓ | — | ✓ | — | pending | pending |
| Incomplete never reported as done: vanished files, cut listings, refused moves, full Mac | ✓ | — | — | — | pending | — |
| Move into itself and merge onto itself refused | ✓ | — | ✓ | ✓ | pending | — |
| Replace is land-then-swap; space checked before replacing | ✓ | — | — | — | pending | — |
| Put back from the trash (folders recreated, free name) | ✓ | — | ✓ | ✓ | pending | — |
| Capability negotiation with R0.10 phones and Macs; paging of huge folders | ✓ | — | — | — | — | — |
| Interrupted transfers resume; per-upload serialisation | ✓ | — | ✓ | — | pending (`interrupted`) | — |
| Live recovery, saved copies, Syncthing, internet mechanisms (regression) | ✓ | ✓ | ✓ | ✓ | pending | pending |

## Results

| Check | Result | Record |
|---|---|---|
| Go `vet` | clean | [vet.txt](results/vet.txt) |
| Go tests, all packages (`-short`) | all `ok` | [go-packages.txt](results/go-packages.txt) |
| Go race detector, all packages | all `ok` (after fixing one race, below) | [race-packages.txt](results/race-packages.txt) |
| R0.11 Go tests | 14 pass: 7 protocol, 3 desktop folder tests, 1 mobile, 2 phone naming, plus the R0.4 confinement test; 23,456-entry folder listed completely through paging | [go-r011.tsv](results/go-r011.tsv) |
| Android unit tests (Robolectric) | 90 pass, 0 fail; 6 new (`StorageAccessTest` 4, `ManifestSyncTest` 1, `ManageActivityTest` +1); 5 new screens in 5 configurations | [android.tsv](results/android.tsv) |
| Android lint | no issues | [android-lint.txt](results/android-lint.txt) |
| Manifest policies | debug PASS (exactly one new permission, `MANAGE_EXTERNAL_STORAGE`); restricted PASS (none); release PASS (none) | [debug](results/android-policy-debug.txt), [restricted](results/android-policy-restricted.txt), [release](results/android-policy-release.txt) |
| APKs | 24.40 MB each (R0.10: 24.31 MB, +0.09 MB); v2-signed with the R0.9 certificate `4f160394…61b1`; 16 KB aligned; version code 11 | [apk-verification.txt](results/apk-verification.txt) |
| Kit rehearsal (Linux) | 29 of 29 | [rehearsal-r011-kit.txt](results/rehearsal-r011-kit.txt) |
| R0.10, R0.9 and R0.8 kits with R0.11 programs | 19 of 19, 14 of 14, 9 of 9 | [r010](results/rehearsal-r010-regression.txt), [r09](results/rehearsal-r09-regression.txt), [r08](results/rehearsal-r08-regression.txt) |
| Desktop captures | 13; 0 unnamed controls; folder endpoints without the token, from another origin or with a foreign Host all 403; `Android/data` listing refused (409) | [capture log](results/desktop-capture.txt), [gallery](gallery/desktop/README.md) |

## Measurements (host, loopback) and regression against R0.10

[bench-r011.csv](results/bench-r011.csv) ([script](../bench/r011/bench.py)). Loopback hides network limits; these show overhead, not Wi-Fi or mobile speed.

| Workload | R0.10 | R0.11 |
|---|---|---|
| Live test: 15 files, 22 MB download | 168.8 MB/s; Mac 20.7 MiB, phone 19.2 MiB | 170.5 MB/s; Mac 22.1 MiB, phone 18.9 MiB |
| File management: 256 MiB upload, 1,000 small uploads | 180.5 MB/s, 1.6 s; Mac 21.4 MiB, phone 20.3 MiB | 185.0 MB/s, 1.4 s; Mac 22.7 MiB, phone 19.5 MiB |
| Folder stress: 5,004 files in 41 folders (12 levels, Unicode, empty folders) + 256 MiB; upload, download back and compare, upload again with skip, copy, move, trash, put back | — | 66.5 s wall, 70.5 s CPU, 50 MiB peak for the Mac app and the simulated phone together (one process) |
| Desktop test tree: 2,004 files and 24 MiB downloaded with structure | — | 0.95 s |
| APK | 24.31 MB | 24.40 MB (both variants) |

No regression beyond noise. Memory stays bounded: the Mac keeps one small record per file (200,000-file limit per operation) and transfers one file at a time per lane.

**Setup actions:** all shared storage needs, once, 4 taps on the phone (All shared storage → Continue → Android's switch → back); each session the usual 2 taps plus the Where choice. Live recovery still needs none.

## Defects found and fixed during R0.11

| Defect | Found by | Fix |
|---|---|---|
| A resumed upload could start while the phone still handled the cut attempt of the same upload id ("the phone's storage refused the change") | race-detector run of the R0.10 test | one handler per upload id at a time |
| Moving a folder onto itself under the same name ("merge") would move nothing and then trash the source | `TestR011FolderOperations` | refused as "already there"; nothing goes to the trash |
| A merge-move trashed the source although some files were skipped | review while testing | the source is trashed only when every file moved; otherwise Incomplete with the reason |
| Replace trashed the old file before the new one had its name (upload, copy, move) | review | land-then-swap: a failure leaves both files |
| A replacing copy on a full phone could trash the old file and then fail | review | free space checked first (`TestR011ReplaceNeverLosesTheOldFileOnAFullPhone`) |
| Moving a folder between storage areas copied without its links and then removed the source with them | review of `DirSource` | refused; the Mac copies, then trashes the source (`TestR011NoSilentLossOnMoves`) |
| An R0.10 phone's cut listing of a huge folder would look complete | design review | capability negotiation; cut listings make the operation Incomplete |
| Folder plans over 1 MiB were rejected by the page limit | review | 64 MiB for plans only |
| The All files access check crashed where no shared storage exists | Robolectric | guarded: no storage means never broad |
| "Withdrawn" was reported before the first grant | review | only after it had been granted |
| The approval screen said "change files" for view-only broad sessions | Android render | title, text and button follow the choice |
| The kit's rehearsal reused a work folder and picked a stale simulated phone | kit rehearsal | separate folders |
| Selections stayed after starting a folder download | desktop captures | cleared |

## Not run, and why

- **Physical phone and emulator:** none here, no KVM. All files access, `StorageManager` volumes, real SD cards and the Android settings screen are untested on a device; Robolectric replaces the grant and the volume list.
- **macOS:** the Darwin programs are cross-compiled; Finder, Gatekeeper, the Keychain helpers (unchanged since R0.9) and drag and drop from Finder were not exercised.
- **Real networks and battery:** only loopback.
