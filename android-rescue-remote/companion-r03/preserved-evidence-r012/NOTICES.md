# R0.12 dependency and licence inventory

Debug evaluation build, not for public distribution. "Shipped" means the file is inside the private kit or APK; "downloaded" means the kit fetches the official release on the owner's request and checks a pinned SHA-256; "test only" means it ran on the host during qualification and is not delivered.

**R0.12 adds one shipped dependency: Syncthing v2.2.0 (MPL-2.0)**, on the phone as an engine built from the official source and on the Mac as the official release program. Companion's own code adds no library; the Java and Go changes use the standard libraries and the existing core modules.

| Component | Version | Licence | How it is used | Delivery | Maintenance (GitHub, 28 Dec 2026) |
|---|---|---|---|---|---|
| Android Rescue core (Go, gomobile AAR) and Mac programs | this branch | project licence | Phone agent, Mac app, kit command lines | Shipped (APK, kit) | — |
| **Syncthing engine (phone)** | v2.2.0, built from `syncthing-source-v2.2.0.tar.gz` (`52c5d17c…5540`), unmodified; `lib/<abi>/libsyncthingnative.so` arm64 `269df83f…2198`, x86_64 `e88ba58d…8bf2` | MPL-2.0; compiled-in modules below | Built-in synchronisation (D-90) | Shipped in `Companion-R012*.apk` (debug variant only) | Active ([syncthing/syncthing](https://github.com/syncthing/syncthing)) |
| **Syncthing (Mac)** | v2.2.0 official `syncthing-macos-arm64-v2.2.0.zip` (`03b1a6e6…e44357`), program `ff0f569e…6f73`, unmodified | MPL-2.0 | Mac end of synchronisation (D-101) | Shipped in the kit (R0.9–R0.11: downloaded on request) | Active |
| restic | 0.20.0 (binary `9263cc41…60d80bf`) | BSD-2-Clause | Optional saved copies on the Mac (R0.9, unchanged) | Shipped in the kit (same file as R0.9) | Active |
| rclone | v1.76.1 (`f8a11796…eac292`) | MIT | Optional off-Mac transport (R0.9) | Downloaded on request | Active |
| Syncthing-Fork (phone) | — | MPL-2.0 | **No longer used or needed** (D-90 supersedes D-68 on the phone) | — | — |
| ntfy app (phone) | owner's choice | Apache-2.0 / GPL-2.0 dual | Optional instant wake, not embedded (D-80) | Owner's choice | Active |
| ntfy server, rest-server, strelaysrv | v2.39.0, 0.15.0, v2.2.0 | Apache-2.0/GPL-2.0, BSD-2-Clause, MPL-2.0 | Host rehearsals, benchmarks; private loopback relay for relay tests | Test only | Active |
| Syncthing (host) | v2.2.0 linux-amd64 | MPL-2.0 | Host tests of the phone engine code and the Mac side | Test only | Active |
| Playwright with Chromium | from the host image | Apache-2.0 | Desktop captures | Test only | — |
| Go module dependencies of the core | unchanged (`core/go.mod`) | as R0.11 | Phone AAR and Mac programs | Shipped (compiled in) | — |
| Android build | AGP 8.13.2, Gradle 8.14.9, NDK 27.2.12479018, Go 1.26.12 | Apache-2.0, BSD-3-Clause | Build only; the engine needs the NDK's clang for cgo SQLite | Build only | — |

## Syncthing engine: what MPL-2.0 requires and how this delivery meets it

| Obligation (MPL-2.0 §3.2) | Met by |
|---|---|
| Make the Source Code Form available, and tell recipients how to get it | The private download set contains the exact `syncthing-source-v2.2.0.tar.gz` used, and [CORRESPONDING_SOURCE.md](CORRESPONDING_SOURCE.md) names it, its SHA-256, the upstream release URL and the build script; the APK's engine is reproducible byte for byte from them |
| Keep the licence and notices | [LICENSE-Syncthing-MPL-2.0.txt](LICENSE-Syncthing-MPL-2.0.txt) (Syncthing's `LICENSE`, unchanged) is in this record, the kit and the download set; the module licence texts are in [syncthing-v2.2.0-module-licences.txt](syncthing-v2.2.0-module-licences.txt) |
| Do not restrict recipients' rights in the MPL-licensed files | The engine is a separate, unmodified program; Companion's own licence does not apply to it |
| Modifications | None. Build flags only (16 KiB page alignment, pinned stamp, `-checklinkname=0` as Syncthing-Fork uses) |

Before any distribution beyond this private kit: a public, lasting source offer (R12-4).

## Modules compiled into the phone engine

From `go version -m` on the built engine (62 modules; 21 MIT, 18 BSD-3-Clause, 15 Apache-2.0, 4 MPL-2.0, 4 BSD-2-Clause). SQLite inside `mattn/go-sqlite3` is public domain. Full texts: [syncthing-v2.2.0-module-licences.txt](syncthing-v2.2.0-module-licences.txt).

| Module | Version | Licence |
|---|---|---|
| `buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go` | v1.36.12-20260825204119-511051f7f437.2 | Apache-2.0 |
| `buf.build/go/protovalidate` | v1.4.1 | Apache-2.0 |
| `cel.dev/cel-go` | v0.33.2 | Apache-2.0 |
| `cel.dev/expr` | v0.25.3 | Apache-2.0 |
| `github.com/AudriusButkevicius/recli` | v0.0.7 | MPL-2.0 |
| `github.com/Azure/go-ntlmssp` | v0.1.1 | MIT |
| `github.com/alecthomas/kong` | v1.17.0 | MIT |
| `github.com/antlr4-go/antlr/v4` | v4.13.1 | BSD-3-Clause |
| `github.com/beorn7/perks` | v1.0.1 | MIT |
| `github.com/calmh/incontainer` | v1.0.0 | MIT |
| `github.com/calmh/xdr` | v1.2.0 | MIT |
| `github.com/ccding/go-stun` | v0.1.6 | Apache-2.0 |
| `github.com/cespare/xxhash/v2` | v2.3.0 | MIT |
| `github.com/cpuguy83/go-md2man/v2` | v2.0.7 | MIT |
| `github.com/go-asn1-ber/asn1-ber` | v1.5.8 | MIT |
| `github.com/go-ldap/ldap/v3` | v3.4.15 | MIT |
| `github.com/gobwas/glob` | v0.2.3 | MIT |
| `github.com/gofrs/flock` | v0.13.2 | BSD-3-Clause |
| `github.com/golang/snappy` | v0.0.4 | BSD-3-Clause |
| `github.com/google/uuid` | v1.6.0 | BSD-3-Clause |
| `github.com/hashicorp/errwrap` | v1.1.0 | MPL-2.0 |
| `github.com/hashicorp/go-multierror` | v1.1.1 | MPL-2.0 |
| `github.com/hashicorp/golang-lru/v2` | v2.0.7 | MPL-2.0 |
| `github.com/jackpal/gateway` | v1.2.0 | BSD-3-Clause |
| `github.com/jackpal/go-nat-pmp` | v1.1.0 | Apache-2.0 |
| `github.com/jmoiron/sqlx` | v1.4.0 | MIT |
| `github.com/julienschmidt/httprouter` | v1.3.0 | BSD-3-Clause |
| `github.com/kballard/go-shellquote` | v0.0.0-20180428030007-95032a82bc51 | MIT |
| `github.com/mattn/go-sqlite3` | v1.14.53 | MIT |
| `github.com/miscreant/miscreant.go` | v0.0.0-20200214223636-26d376326b75 | MIT |
| `github.com/munnerz/goautoneg` | v0.0.0-20191010083416-a7dc8b61c822 | BSD-3-Clause |
| `github.com/pierrec/lz4/v4` | v4.1.33 | BSD-3-Clause |
| `github.com/pkg/errors` | v0.9.1 | BSD-2-Clause |
| `github.com/posener/complete` | v1.2.3 | MIT |
| `github.com/prometheus/client_golang` | v1.25.0 | Apache-2.0 |
| `github.com/prometheus/client_model` | v0.6.3 | Apache-2.0 |
| `github.com/prometheus/common` | v0.72.0 | Apache-2.0 |
| `github.com/prometheus/procfs` | v0.22.0 | Apache-2.0 |
| `github.com/quic-go/quic-go` | v0.65.0 | MIT |
| `github.com/rcrowley/go-metrics` | v0.0.0-20250401214520-65e299d6c5c9 | BSD-2-Clause |
| `github.com/riywo/loginshell` | v0.0.0-20200815045211-7d26008be1ab | MIT |
| `github.com/russross/blackfriday/v2` | v2.1.0 | BSD-2-Clause |
| `github.com/shirou/gopsutil/v4` | v4.26.10 | BSD-3-Clause |
| `github.com/syncthing/notify` | v0.0.0-20250528144937-c7027d4f7465 | MIT |
| `github.com/syndtr/goleveldb` | v1.0.1-0.20220721030215-126854af5e6d | BSD-2-Clause |
| `github.com/thejerf/suture/v4` | v4.0.6 | MIT |
| `github.com/tklauser/go-sysconf` | v0.4.0 | BSD-3-Clause |
| `github.com/tklauser/numcpus` | v0.12.0 | Apache-2.0 |
| `github.com/urfave/cli` | v1.22.17 | MIT |
| `github.com/vitrun/qart` | v0.0.0-20160531060029-bf64b92db6b0 | Apache-2.0 |
| `github.com/willabides/kongplete` | v0.4.0 | MIT |
| `github.com/wlynxg/anet` | v0.0.5 | BSD-3-Clause |
| `go.yaml.in/yaml/v3` | v3.0.5 | Apache-2.0 |
| `golang.org/x/crypto` | v0.59.0 | BSD-3-Clause |
| `golang.org/x/exp` | v0.0.0-20261007192929-f45ad48fbe92 | BSD-3-Clause |
| `golang.org/x/net` | v0.62.0 | BSD-3-Clause |
| `golang.org/x/sys` | v0.50.0 | BSD-3-Clause |
| `golang.org/x/text` | v0.44.0 | BSD-3-Clause |
| `golang.org/x/time` | v0.16.0 | BSD-3-Clause |
| `google.golang.org/genproto/googleapis/api` | v0.0.0-20260819154853-08b0e4226688 | Apache-2.0 |
| `google.golang.org/genproto/googleapis/rpc` | v0.0.0-20260819154853-08b0e4226688 | Apache-2.0 |
| `google.golang.org/protobuf` | v1.36.12 | BSD-3-Clause |

## restic licence (reproduced for the shipped binary, unchanged since R0.9)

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

rclone (MIT) is not redistributed by the kit; its official archive, which the kit downloads unchanged, carries its own licence file.
