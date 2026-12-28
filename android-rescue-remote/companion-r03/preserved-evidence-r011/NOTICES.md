# R0.11 dependency and licence inventory

Debug evaluation build, not for public distribution. "Shipped" means the file is inside the private kit or APK; "downloaded" means the kit fetches the official release on the owner's request and checks a pinned SHA-256; "test only" means it ran on the host during qualification and is not delivered.

**R0.11 adds no new dependency.** Shared-storage access, whole-folder operations, capabilities and restore use the Go and Java standard libraries, Android's `StorageManager` and All files access, and the existing core modules. The kit's `folders.py` uses only Python's standard library (macOS `/usr/bin/python3`). The components below are those of R0.10, re-checked on 28 December 2026.

| Component | Version | Licence | How it is used | Delivery | Maintenance (GitHub, 28 Dec 2026) |
|---|---|---|---|---|---|
| Android Rescue core (Go, gomobile AAR) and Mac programs | this branch | project licence | Phone agent, Mac app, kit command lines | Shipped (APK, kit) | — |
| restic | 0.20.0 (binary `9263cc41…60d80bf`) | BSD-2-Clause | Optional saved copies on the Mac (R0.9, unchanged) | Shipped in the kit (unmodified official binary, same file as R0.9) | Active |
| rclone | v1.76.1 (`f8a11796…eac292`) | MIT | Optional off-Mac transport (R0.9) | Downloaded on request | Active |
| Syncthing | v2.2.0 (`03b1a6e6…e44357`) | MPL-2.0 | Optional continuous copies on the Mac (R0.9) | Downloaded on request | Active |
| Syncthing-Fork (phone) | v2.2.0.2 evaluated | MPL-2.0 | Optional, installed by the owner; **not embedded** (D-78, D-88, [reassessment](SYNCTHING_INTEGRATION.md)) | Owner's choice | Active ([researchxxl/syncthing-android](https://github.com/researchxxl/syncthing-android)); official app archived Dec 2024 |
| `libsyncthingnative.zip` | v2.2.0.2 (`ea30a7d6…76cdd0`) | MPL-2.0 | Measured again for the R0.11 packaging estimate | Test only (not shipped) | — |
| Syncthing (host) | v2.2.0 linux-amd64 | MPL-2.0 | On-demand embedding prototype (`TestR011SyncthingOnDemand`) | Test only | Active |
| ntfy app (phone) | owner's choice | Apache-2.0 / GPL-2.0 dual | Optional instant wake (UnifiedPush distributor), not embedded (D-80) | Owner's choice | Active |
| ntfy server | v2.39.0 official release | Apache-2.0 / GPL-2.0 dual | Mailbox for host rehearsals and benchmarks on loopback | Test only | Active |
| rest-server, strelaysrv | 0.15.0, v2.2.0 | BSD-2-Clause, MPL-2.0 | R0.9 regression tests | Test only | Active |
| Playwright with Chromium | from the host image | Apache-2.0 | Desktop captures | Test only | — |
| Go module dependencies of the core | unchanged (`core/go.mod`): coder/websocket ISC, pion/* MIT, quic-go MIT, golang.org/x/* BSD-3-Clause, google/uuid BSD-3-Clause, wlynxg/anet BSD-3-Clause | as listed | Phone AAR and Mac programs | Shipped (compiled in) | — |
| Android libraries | unchanged (Robolectric, JUnit for tests only) | Apache-2.0 / EPL-1.0 | Unit tests | Test only | — |

restic's third-party modules are compiled into the official binary under their own permissive licences ([go.mod at v0.20.0](https://github.com/restic/restic/blob/v0.20.0/go.mod)). Before any public distribution, collect their licence texts (gate, not done for this private debug kit).

## restic licence (reproduced for the shipped binary)

```
BSD 2-Clause License

Copyright (c) 2014, Alexander Neumann <alexander@bumpern.de>
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

Syncthing (MPL-2.0) and rclone (MIT) are not redistributed by the kit; their official archives, which the kit downloads unchanged, carry their own licence files.
