# R0.12 qualification: integrated synchronisation

**Host-qualified debug prototype.** Every result ran on a Linux amd64 host: Go tests with the real phone engine code (`mobile.SyncEngine`), the real desktop app and real Syncthing v2.2.0 programs over loopback TCP or a private loopback relay, Robolectric tests of the real Android code, the desktop page in headless Chromium, and the kit's own scripts with a `shasum` shim. The Android engine binary was built and packaged but **never executed**: no emulator (no KVM here), physical phone or Mac ran it. Owner acceptance is pending ([guide](../docs/PHYSICAL_ACCEPTANCE_R012.md)).

Evidence classes: **H** host test with real code paths and real Syncthing · **R** Robolectric (real Android code, JVM, fake core) · **S** simulated phone (real Go engine code, simulated owner) · **K** kit rehearsal on Linux · **P** physical phone · **M** macOS.

## Capability matrix (R0.12 additions; earlier rows in their records)

| Capability | H | R | S | K | P | M |
|---|---|---|---|---|---|---|
| One Android app: engine inside Companion (debug), no Syncthing-Fork | ✓ (APK contents) | ✓ | — | — | pending | — |
| Engine built from upstream source, reproducible, 16 KiB aligned, checked before packaging | ✓ | — | — | — | — | — |
| ABI APKs (arm64-v8a, x86_64) and universal; native code extracted at install | ✓ (aapt2, apksigner, zipalign) | — | — | — | pending (install) | — |
| Off by default; separate consent; only recovery folders on internal storage; needs All files access | — | ✓ | — | — | pending (`sync`) | — |
| Automatic setup over the sealed pairing channel; nothing typed on the Mac | ✓ | ✓ | ✓ | ✓ | pending (`sync`) | pending |
| Offer only when the choice changes; newer offers only; another phone's folder ids refused; replayed offers ignored after off | ✓ | — | — | — | — | — |
| Sync requests served only when on, answered, within Wi‑Fi/charging/battery | ✓ | ✓ | — | — | pending | — |
| Visible window with progress, speed, time left and Stop; ends when done | ✓ (events) | ✓ (notification) | ✓ | — | pending | — |
| Stop, turning off, All files access withdrawn end the engine at once | ✓ (Stop) | ✓ (off, permission) | ✓ | ✓ (off) | pending | — |
| Phone send-only: a file written on the Mac never reaches the phone | ✓ | — | ✓ | — | pending | — |
| Deletion and edit on the phone: mirror updated, earlier versions kept | ✓ | — | ✓ | ✓ | pending (`sync`) | pending |
| Nested and empty folders, duplicates, Unicode names | ✓ | — | ✓ | — | pending | — |
| Trash, `.arr-*` and Android's private folders never synchronised; engine's `.stignore` removed when off; owner's own kept | ✓ | ✓ | ✓ | — | pending | — |
| Direct sync: 281 MiB, 1 GiB, 5,000 small files, incremental | ✓ | — | ✓ | — | pending (`sync`, `sync-1gib`) | pending |
| Relay-only sync: 1 GiB unlimited, 281 MiB at 4 MiB/s, 117 MiB at 8 MiB/s | ✓ (private relay) | — | ✓ | — | pending (`sync-relay`, public relays) | pending |
| Interrupted transfer resumes without starting over | ✓ | — | ✓ | — | pending (`sync`) | — |
| Engine left behind by a killed app is ended by the next window | ✓ | — | — | — | pending | — |
| Control interface only on a private Unix socket with a per-start key | ✓ | — | — | — | pending | pending |
| Turning synchronisation off: Mac stops receiving, keeps files; on again sets up again | ✓ | ✓ | ✓ | ✓ | pending (`sync-off`) | pending |
| Phone removes the Mac / Mac forgets the phone: receiving ends, files stay, engine identity deleted on the phone | ✓ | ✓ | ✓ | — | pending | — |
| Live recovery works with synchronisation off; no regression in live, folders, saved copies, internet mechanisms | ✓ | ✓ | ✓ | ✓ | pending | pending |
| Direct recovery unavailable → synchronised folders shown with *Synchronise now*; mailbox only for small files | — | — | ✓ (page) | — | pending | pending |
| Network changes and offline phone during a window | ✓ (offline = window ends, resumes next) | — | ✓ | — | pending (Wi-Fi roaming untested) | — |
| Low storage on the Mac | — (not simulated; the engine's `minDiskFree` and a plain-language message exist) | — | — | — | pending | pending |
| Memory pressure on the phone | — | — | — | — | pending | — |

## Results

| Check | Result | Record |
|---|---|---|
| Go `vet` | clean | [vet.txt](results/vet.txt) |
| Go tests, all packages (`-short`, real programs set) | 16 packages `ok` | [go-packages.txt](results/go-packages.txt) |
| Go race detector, all packages (`-short`) | 16 packages `ok`, after fixing two races (below) | [race-packages.txt](results/race-packages.txt) |
| R0.12 Go tests | 7 pass: setup, direct, nested/empty/duplicates, ignore rules, versions, Mac cannot reach the phone, off and on, live recovery with sync off, phone removes Mac (`TestR012SyncSetupDirectDeletionAndOff`); relay, progress, Stop, resume, Mac forgets phone (`TestR012SyncRelayInterruptResume`); unsafe configs, offers, engine lifecycle with stale engine and socket, request gating, ignore-file cleanup (`mobile`) | [go-r012.txt](results/go-r012.txt) |
| `internal/stsync` with real Syncthing | 4 pass (R0.9 tests keep passing with the R0.12 engine options) | [stsync.txt](results/stsync.txt) |
| `internal/e2e` in full (not `-short`) | the R0.7/R0.8 network matrices passed in one 28-minute run that then reached the package timeout; every other e2e test passed in a separate run (704 s) | console only (not kept) |
| Android unit tests (Robolectric) | 98 pass, 0 fail; `SyncTest` 8 new, `GalleryTest` 4 new screens | [android.tsv](results/android.tsv) |
| Android lint | no issues | [android-lint.txt](results/android-lint.txt) |
| Manifest policies | debug, restricted, release PASS; **permissions identical to R0.11** | [debug](results/android-policy-debug.txt), [restricted](results/android-policy-restricted.txt), [release](results/android-policy-release.txt) |
| APKs | six (debug and restricted × arm64, x86_64, universal); version code 12; R0.9 certificate `4f160394…61b1`; v2 verified; zipalign 16 KiB; engine LOAD 0x4000 | [apk-verification.txt](results/apk-verification.txt) |
| Engine build | two clean builds byte-identical; packaged files match `syncthing-engine.sha256` | [engine-build.txt](results/engine-build.txt) |
| Kit rehearsal R0.12 (Linux) | 35 of 35 (synchronisation with the simulated phone: set up, verified, deletion kept, off) | [rehearsal-r012-kit.txt](results/rehearsal-r012-kit.txt) |
| Earlier kits with R0.12 programs | R0.11 29/29, R0.10 19/19, R0.9 14/14, R0.8 9/9 | [r011](results/rehearsal-r011-kit.txt), [r010](results/rehearsal-r010-kit.txt), [r09](results/rehearsal-r09-kit.txt), [r08](results/rehearsal-r08-kit.txt) |
| Desktop page (Chromium) | 5 synchronisation captures, 0 unnamed controls, no manual-link controls; R0.11's 13 captures rerun (403 on every cross-origin or foreign-host probe) | [desktop-capture.txt](results/desktop-capture.txt), [r011 screens](results/desktop-capture-r011-screens.txt) |
| Performance against R0.11 | no regression in live recovery; synchronisation measured end to end | [PERFORMANCE.md](PERFORMANCE.md) |

## Defects found and fixed during R0.12

| Defect | Found by | Fix |
|---|---|---|
| Syncthing v2 runs a monitor and a worker even with `--no-restart`: the recorded pid was the monitor, so a stale-engine kill or measurements could miss the worker | process listing during the benchmark | `STMONITORED=1`: one process (D-91) |
| Unknown message types are rejected by the mailbox envelope, so the first offers never arrived | first end-to-end test | `sync_offer`/`sync_link` registered with a 30-day validity |
| A sync request was gated on the previous check-in's computer answer, so an "unlink" in the same poll did not stop a window | `TestSyncGatingOnPhone` | gate on the newest answer |
| The engine wrote `.stignore` into the owner's folder and left it there | kit rehearsal (hash list mismatch) | marked file, removed on off, deselect and removal; owner's own file never replaced (D-96) |
| The Android engine build was not reproducible (`SOURCE_DATE_EPOCH=0` falls back to the current time in upstream `build.go`) | rebuild comparison | pinned build stamp |
| `GET /api/state` read a running job's start, end and window counters without the journal lock (R0.7 code) | race detector, new test with a live job during sync | `Journal.Counters()` |
| Test-side race on the simulated phone's window list | race detector | locked accessor |
| The phone's sent-bytes counter could start after the first bytes | benchmark (sent < data) | a fresh engine's counter starts at 0 |

## Not run, and why

- **Android engine execution** (emulator or phone): no KVM here. The arm64 and x86_64 engines were built, aligned and packaged; that they start under Android's sandbox (exec from `nativeLibraryDir`, SELinux, Unix socket in app storage) is the first check of `bash accept-r012.sh sync`.
- **Syncthing's public discovery and relays**: tests use Offline mode by design (₹0 terms, no public traffic from CI). `sync-relay` covers it on real networks.
- **Battery, thermal, memory pressure, Android 15 `dataSync` limits**: device-only.
- **Low storage on the Mac**: not simulated; Syncthing's `minDiskFree` stops pulling and the page shows a plain-language problem.
- **Full `internal/e2e` in one run**: it needs more than the 28-minute timeout used; it was split into two runs (above), both passing.
