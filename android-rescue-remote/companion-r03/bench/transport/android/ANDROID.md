# Android compatibility facts (R0.3)

No device was used. These are desk checks plus local builds and artifact inspection.
Source paths below are under `$CARGO_HOME/registry/src/index.crates.io-1949cf8c6b5b557f/`, with
`CARGO_HOME=/projects/sandbox/r02/bench/iroh/.cache/cargo-home`.

## Binding paths

| Candidate | Language | Android path |
|---|---|---|
| pion-dc, pion-dc-tuned | Go | gomobile `bind` AAR, or a Go `c-shared`/executable built with the NDK. |
| ice-quic | Go (`icequic` package) | Same as pion: gomobile. It shares pion/ice and its transitive `wlynxg/anet` dependency. |
| iroh | Rust | The official iroh-ffi AAR `computer.iroh:iroh-android:2.0.0` (Kotlin plus a uniffi/JNA binding), or our own Rust code built with cargo-ndk. |

## Go cross-build check

The Go cross-build was run on the ice-quic binary, which also contains the pion candidates:
`GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -ldflags=-checklinkname=0 ./cmd/tbench`.

- With the flag, the build **succeeds** (`go-android-build.log`, exit 0). The output is an `ELF 64-bit LSB pie executable, ARM aarch64 … interpreter /system/bin/linker64` of 16.5 MB, unstripped and with debug info.
- Without `-checklinkname=0`, the build **fails** with `link: github.com/wlynxg/anet: invalid reference to net.zoneCache` (`go-android-build-nolinkflag.log`). anet is pulled in by pion/transport and pion/ice for Android interface enumeration. Every Go candidate therefore needs `-ldflags=-checklinkname=0` on Android with Go ≥1.23, gomobile included.

## iroh-android AAR

These are the facts for `computer.iroh:iroh-android:2.0.0` from Maven Central (`iroh-android-2.0.0.pom` is saved here).

- **AAR size:** 23,614,068 bytes. The SHA-1 is 344466794bd12ecd1d5b4e1021112791cc2c4884, which matches Central's `.sha1`.
- **Native libraries:** there are 4 ABIs of `jni/<abi>/libiroh_ffi.so`, listed in the table below.
- **Page alignment:** the arm64 `.so` has LOAD segments aligned to `0x4000`. That is 16 KiB page size, which Google Play requires for apps targeting Android 15+.
- **Shared-library dependencies:** the arm64 `.so` needs only `libdl.so`, `libm.so` and `libc.so`. Its strings include `iroh-1.7.0`, `iroh-relay-1.7.0` and `noq-proto-1.7.0`, so it is the same iroh stack that was benchmarked.
- **Java/Kotlin code:** `classes.jar` is 1.3 KB (`IrohAndroid` for JNI initialisation).
- **POM dependencies:**
  - `computer.iroh:iroh:2.0.0`, which contains the uniffi Kotlin bindings;
  - **JNA** `net.java.dev.jna:jna:5.17.0@aar`, which the POM declares in place of the 5.15.0 jar pulled by `computer.iroh:iroh`;
  - `kotlin-stdlib 2.2.21`;
  - `kotlinx-coroutines-core` / `-android 1.9.0`.
  - JNA's AAR bundles its own `libjnidispatch.so` per ABI, which adds to the APK.

| ABI | Uncompressed `.so` | Compressed in AAR |
|---|---|---|
| arm64-v8a | 13.2 MB | 5.8 MB |
| armeabi-v7a | 9.1 MB | 5.3 MB |
| x86 | 14.6 MB | 6.3 MB |
| x86_64 | 14.8 MB | 6.3 MB |

## NAT traversal requirements

### iroh 1.7.0: public address discovery needs iroh relays, and there is no STUN

These statements were checked against the iroh 1.7.0 source:

- **Probe types:** the net report knows only three probe types. `iroh-1.7.0/src/net_report/probes.rs:25-34` defines `enum Probe { Https, QadIpv4, QadIpv6 }`, and the default probe set is `{QadIpv4, QadIpv6, Https}` (`probes.rs:188`).
- **QAD is the address discovery:** `iroh-1.7.0/src/net_report.rs:88-98` says the HTTPS latency probes "are performed in addition to the QUIC address discovery (QAD) probes. In networks that do not allow QUIC traffic, they are the only way to detect relay latencies."
- **QAD targets the relays over QUIC/UDP:** QAD probes iterate the relay map (`net_report.rs:494-530`, `let relays = self.relay_map.relays()` at :504). `run_probe_v4` (`net_report.rs:826-850`) resolves the relay's address, opens a QUIC connection to it (`quic_client.create_conn(relay_addr, …)`), and reads `conn.observed_external_addr()`. That is the QUIC address-discovery extension. The relay's QUIC port defaults to UDP 7842 (`iroh-relay-1.7.0/src/defaults.rs:7`).
- **No relays means no reports:** `iroh-1.7.0/src/socket.rs:1771-1778` (`re_stun`) says "Reports don't run if relays aren't available, so inject a default one." In that case no public address is discovered at all.
- **No STUN client:** `grep -i stun` over `iroh-1.7.0/src` finds only the legacy name `re_stun` and its timer (`socket.rs:1090, 1467-1564`) and a metric name. There is no STUN client, so a public STUN server cannot substitute for a relay.
- **NAT traversal itself:** holepunching is the QUIC NAT traversal extension in noq. It is triggered per connection by the client (`socket/remote_map/remote_state.rs:517-560`, `trigger_holepunching`) and exchanges address candidates inside the QUIC connection. That connection must already exist, normally through a relay.

The consequence for cross-NAT holepunching is that iroh needs a reachable iroh relay. The relay must serve both HTTPS (the relay path and signaling) and QUIC on UDP (QAD).

- **n0's public relays:** R0.2 recorded n0's public relays as "development and hobby use only" (`r02/proto/docs/ARCHITECTURE_COMPARISON.md:21`). That quote could not be re-fetched here: docs.iroh.computer returned HTTP 403. The defaults list n0 hosts such as `use1-1.relay.n0.iroh.link` (`iroh-1.7.0/src/defaults.rs:27-33`).
- **Cloudflare Workers:** Workers accept only HTTP/WebSocket and cannot serve UDP, so they cannot host QAD.

### ICE candidates (pion-dc, pion-dc-tuned, ice-quic)

- **What they need:** these work with any free public STUN server, such as `stun:stun.cloudflare.com:3478`, plus any signaling channel. Signaling can be the existing R0.2 Workers WSS relay room, because it carries only ufrag/pwd/candidates/SPKI or SDP.
- **STUN support:** `icequic.Config.STUNURLs` passes the URLs to `ice.WithUrls` and adds srflx candidates (`icequic/icequic.go`, `NewPeer`).
- **Symmetric NATs:** these still need TURN or the relay fallback, as for every candidate.

## Caveats

- Neither the AAR nor the Go binary was run on a device.
- gomobile bind itself was not run, because there is no Android SDK/NDK in the sandbox. Only the pure-Go (`CGO_ENABLED=0`) cross-link was checked.
