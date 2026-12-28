# R0.9 dependency and licence inventory

Debug evaluation build, not for public distribution. "Shipped" means the file is inside the private kit or APK; "downloaded" means the kit fetches the official release on the owner's request and checks a pinned SHA-256; "test only" means it ran on the host during qualification and is not delivered.

| Component | Version | Licence | How it is used | Delivery | Maintenance (GitHub, 28 Dec 2026) |
|---|---|---|---|---|---|
| restic | 0.20.0 (`restic_0.20.0_darwin_arm64.bz2`, SHA-256 `0962c515…77dfb7`; binary `9263cc41…60d80bf`) | BSD-2-Clause | Saved-copy engine on the Mac, driven through its documented command line | Shipped in the kit (unmodified official binary) | Released 19 Nov 2026, active |
| rclone | v1.76.1 (`rclone-v1.76.1-osx-arm64.zip`, SHA-256 `f8a11796…eac292`) | MIT | Optional transport for an off-Mac copy to storage the owner already has (`rclone:` repositories) | Downloaded on request (`providers`) | Released 9 Dec 2026, active |
| Syncthing | v2.2.0 (`syncthing-macos-arm64-v2.2.0.zip`, SHA-256 `03b1a6e6…e44357`) | MPL-2.0 | Optional continuous copies on the Mac, unmodified, through its REST API | Downloaded on request (`providers`); source at the [v2.2.0 tag](https://github.com/syncthing/syncthing/tree/v2.2.0) | Released 8 Dec 2026, active |
| Syncthing-Fork (phone) | v2.2.0.x | MPL-2.0 | Installed by the owner from F-Droid, Google Play or GitHub; Android Rescue does not bundle or control it | Owner's choice | Releases weekly in Dec 2026 ([researchxxl/syncthing-android](https://github.com/researchxxl/syncthing-android)); the official syncthing-android was archived Dec 2024 |
| rest-server | 0.15.0 | BSD-2-Clause | Append-only NAS stand-in for qualification | Test only | Active |
| strelaysrv | v2.2.0 | MPL-2.0 | Private loopback relay for qualification; never the public pool | Test only | Active |
| ntfy server | v2.39.0 official release | Apache-2.0 / GPL-2.0 dual | Mailbox regression tests (as R0.8) | Test only | Active |
| Go module dependencies of the Android Rescue core | unchanged from R0.8 (`core/go.mod`): coder/websocket ISC, pion/* MIT, quic-go MIT, golang.org/x/* BSD-3-Clause, google/uuid BSD-3-Clause, wlynxg/anet BSD-3-Clause | as listed | Phone AAR and Mac programs | Shipped (compiled in) | — |

R0.9 adds **no new Go, Android or JavaScript dependency**: the restic driver, Syncthing client, saved-copy logic and Keychain helper use the standard libraries and Apple's Security framework.

restic's own third-party modules (for example `klauspost/compress`, `restic/chunker`, `spf13/cobra`, cloud SDKs) are compiled into the official binary under their own permissive licences; the list is in restic's [go.mod at v0.20.0](https://github.com/restic/restic/blob/v0.20.0/go.mod). Before any public distribution, collect their licence texts from that tag (gate, not done for this private debug kit).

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
