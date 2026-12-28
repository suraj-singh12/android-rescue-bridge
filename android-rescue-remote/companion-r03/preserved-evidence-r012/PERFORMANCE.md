# R0.11 and R0.12 compared

Linux amd64 host (8 cores, 30 GiB), loopback, 28 December 2026. Both builds ran the same workloads in the same session: R0.11 from `ee51caeb` (a worktree), R0.12 from this branch. These figures measure protocol and program overhead, not Android, Wi-Fi, mobile networks or Syncthing's public relays. **Host evidence only.**

## Live recovery and file management (unchanged path)

`bench/r011/bench.py` (the R0.10 workload plus folder stress), [R0.11](results/bench-live-r011.csv) · [R0.12](results/bench-live-r012.csv); 1 GiB single-file variant [R0.11](results/bench-live-1GiB-r011.csv) · [R0.12](results/bench-live-1GiB-r012.csv).

| Workload | R0.11 | R0.12 |
|---|---|---|
| Live download, 15 files 22 MB, SHA-256 verified | 162.5 MB/s, Mac 21.5 MiB, phone 19.2 MiB | 163.4 MB/s, Mac 21.4 MiB, phone 19.8 MiB |
| Approved upload 256 MiB + 1,000 small files | 176.7 MB/s, 1,000 in 1.4 s | 180.8 MB/s, 1,000 in 1.6 s |
| Folder stress: 5,004 files + 256 MiB up, down and compared, copy, move, trash, put back | 66.4 s, 70.3 CPU s, 50 MiB | 66.0 s, 71.1 CPU s, 50 MiB |
| One 1 GiB file: upload; download and byte-compare | 7.4 s; 29.6 s | 7.5 s; 29.6 s |

No regression: differences are within run-to-run variation (the R0.11 record from earlier the same day had 176.5 MB/s live download).

## Synchronisation

R0.11 had no integrated synchronisation. Its closest equivalents are the R0.9 optional path (Syncthing-Fork installed separately, linked by hand) and the R0.11 on-demand prototype (`TestR011SyncthingOnDemand`, two Syncthing programs configured by the test, no phone-side app code). R0.12 measures the whole product path ([bench-sync-r012.csv](results/bench-sync-r012.csv), `TestR012BenchIntegratedSync`): the simulated owner turns synchronisation on, the offer travels over the paired mailbox, the Mac sets itself up and asks, the phone's check-in serves a window running Companion's `mobile.SyncEngine` with the real Syncthing program, and the Mac receives and verifies. "Setup" is turning on → connected; "transfer" is connected → every folder up to date on the Mac.

| Scenario | R0.11 (rerun today) | R0.12 integrated |
|---|---|---|
| Setup interactions | Separate app: install Syncthing-Fork, add the Mac by QR, copy the phone's ID into the Mac page, Link, share each folder as Send only, Keep copies on the Mac (≈ 8 steps across 3 apps, per folder) | Phone: tick, choose folders, Turn on (3 taps); Mac: none |
| 1,041 files, 281 MiB, direct | prototype: 6.5 s from engine start, phone engine 3.0 CPU s, 132 MiB peak (two processes) | setup 2.2 s + transfer 5.8 s = 8.1 s (48 MiB/s); phone engine 3.2 CPU s, 108 MiB peak; Mac engine 4.9 CPU s, 74 MiB |
| Incremental: 5 edits + 1 new photo | prototype: 2.3 s to in sync | 15.4 s from *Synchronise now* to the window's end (engine start, scan, transfer, 3 s confirmation, stop) |
| One 1 GiB video, direct | — | transfer 13.8 s (74 MiB/s), 16.1 s from turning on; an earlier run 9.8 s (105 MiB/s); phone 4.6 CPU s, 111 MiB |
| One 1 GiB video, private loopback relay, no rate limit | — | transfer 11.8 s (87 MiB/s), 14.0 s total; phone 4.3 CPU s, 92 MiB |
| 1,041 files, 281 MiB, private relay at 4 MiB/s per session | R0.9 record: 69.9 s | transfer 75.9 s (3.7 MiB/s), 78.1 s total; phone 134 MiB peak |
| 5,000 small files (12 MiB), 50 folders | — | transfer 15.8 s; phone 7.7 CPU s, 103 MiB; Mac 14.6 CPU s, 174 MiB |
| Engine start → ready | 0.31–0.33 s | 0.33–0.36 s |
| Engine stop | — | 22–55 ms (one earlier run: 10.0 s, the kill grace) |
| Engine storage on the phone after the run | — | 0.4 MiB (1 GiB file) to 4.1 MiB (5,000 files) |
| Resume after Stop (96 MiB video plus 21 MiB of photos over a relay at 8 MiB/s) | — | first window 80.7 MiB sent, Stop, second window 44.5 MiB; together 7 % above the 117 MiB of data, so nothing started over ([TestR012SyncRelayInterruptResume](results/go-r012.txt)) |

Idle memory: the engine's resident memory in its last second (up to date, about to stop) equals its peak in these runs (92–134 MiB), because Go keeps freed memory until it is returned to the system. Between windows the engine is not running: 0 CPU and 0 memory.

## Package and install size

| Build | R0.11 | R0.12 |
|---|---|---|
| Debug APK, universal | 24.40 MB | 42.65 MB |
| Debug APK, arm64-v8a | — | 20.70 MB |
| Debug APK, x86_64 | — | 22.29 MB |
| Restricted APK, universal / arm64 / x86_64 | 24.40 MB / — / — | 24.94 / 12.17 / 13.11 MB (no engine) |
| Native code installed on an arm64 phone (debug) | 11.8 MB inside the APK, not extracted | 53.6 MB extracted (core 11.8 MB + engine 41.7 MB) |
| Clean-install footprint on arm64 (APK + extracted code) | ≈ 24.4 MB | ≈ 74.3 MB from the arm64 APK, ≈ 96.2 MB from the universal APK |
| Mac kit | Rescue-R011.zip | Rescue-R012.zip 87.5 MB (adds the 37.2 MB Syncthing program) |

The engine compresses from 41.7 MB to 15.6 MB in the APK; Android extracts it at install so it can run (D-100).

## Battery and real networks

Not measurable on this host. The kit's `sync-1gib` phase asks for the phone's battery reading after one 1 GiB synchronisation; `sync-relay` measures a real relay path on the owner's networks.
