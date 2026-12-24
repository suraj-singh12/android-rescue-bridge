# R0.3 direct-transport bench (Android Rescue Remote)

Four direct-path transports compared under identical, seeded network conditions on 127.0.0.1.
Each candidate runs as two separate OS processes: phone (sender) and desktop (receiver).
Each process binds a fixed port and reaches its peer only through `udpem`, a userspace UDP
impairment forwarder.

- Results: `results/SUMMARY.md` (medians), raw data in `results/raw/runs.jsonl` (132 runs, one JSON line per run with both endpoint reports, rusage and the udpem stats dump), per-run logs in `results/logs/<scenario>/<candidate>-t<trial>/`.
- Recommendation: `RECOMMENDATION.md`. Android facts: `android/ANDROID.md`.
- pion-dc-tuned parameter search: `results/tune/tune.txt` and `results/tune/tune.jsonl`.

## Versions

| Component | Version |
|---|---|
| Go | 1.25.1 (GOTOOLCHAIN=local) |
| pion/webrtc | v4.2.30 (pion/ice v4.4.10, pion/sctp v1.12.3, pion/dtls v3.1.16) |
| quic-go | v0.61.0. This is the newest release that builds with Go 1.25: v0.62.0 through v0.67.0 declare `go 1.26.0`. |
| iroh | 1.7.0 (noq 1.7.0), with the R0.2 Cargo.lock reused offline |
| rustc / cargo | 1.92.0 |
| Host | Linux x86_64, 8 cores, loopback only |

## Layout

| Path | What |
|---|---|
| `udpem/` | Forwarder package plus unit tests (`udpem_test.go`) |
| `cmd/udpem/` | Forwarder CLI: flags, schedule, HTTP control, JSON stats at exit |
| `icequic/icequic.go` | Reusable ICE (pion/ice v4) + QUIC (quic-go) package |
| `cmd/tbench/` | Go endpoints: `pion-dc`, `pion-dc-tuned`, `ice-quic` |
| `internal/bench/` | Shared transfer protocol, PRNG, hashing, metrics |
| `iroh/` | Rust crate `iroh-bench-r03`: an extended copy of R0.2's bench (original kept as `src/main_r02.rs.orig`) |
| `shim/nodirect.c` | LD_PRELOAD shim, used for iroh only (see "Bypass prevention") |
| `cmd/orch/` | Orchestrator: runs udpem, desktop and phone per run and writes the JSONL |
| `summarize.py` | Builds `results/SUMMARY.md` |

## Topology and ports

```
desktop 127.0.0.1:41001 ⇄ F1 127.0.0.1:41011 [udpem] F2 127.0.0.1:41012 ⇄ phone 127.0.0.1:41002
                          (after REBIND, F1 is 127.0.0.1:41013)
```

- d2p is desktop→phone and p2d is phone→desktop. Impairments apply to both directions.
- Desktop: the receiver, WebRTC offerer, ICE controlling agent, QUIC client, iroh client.
- Phone: the sender, WebRTC answerer, ICE controlled agent, QUIC server, iroh server.

## udpem

udpem uses a static two-socket design and seeded randomness, with one PCG stream per direction.
It provides these impairments:

- one-way delay;
- jitter, with FIFO order kept (no reordering);
- Bernoulli loss;
- Gilbert-Elliott loss (`--ge-p`, `--ge-r`, `--ge-loss-bad`);
- a rate limit modelled as a serialising link with a drop-tail queue bounded in milliseconds of line rate (`--rate 20M --queue-ms 100`; rate accounting adds 28 bytes of IPv4+UDP header per packet);
- blackout;
- REBIND: Sd is replaced by a new socket on 41013 and the old one is closed. The desktop then sees phone packets arrive from 41013 and must send to 41013.

Control options:

- Schedule flags: `--blackout-at 2s --blackout-for 5s`, `--rebind-at 2s`. By default the schedule clock starts with udpem. With `--sched-after-bytes N`, it starts once N bytes have been forwarded.
- HTTP control (`--control 127.0.0.1:41020`): `GET /stats`, `POST /blackout?for=5s`, `POST /rebind`.
- Stats: at exit (SIGTERM, SIGINT or `--duration`), udpem writes JSON to `--stats` with per-direction rx, forwarded and dropped counts by cause, plus timestamped events.

Unit tests (`go test -v ./udpem`), last run:

| Test | Result |
|---|---|
| 5% Bernoulli loss | 4.87% |
| Gilbert-Elliott, p=0.0045, r=0.222 | 2.09% (expected 1.99%) |
| 40 ms delay | mean 40.36 ms, worst overshoot 1.16 ms |
| 20 Mbit/s rate limit | 20.01 Mbit/s measured at 2× offered load, with drop-tail drops |
| Blackout and rebind | Semantics verified |

## Candidates

**(a) pion-dc** uses the R0.2 `webrtc.go` configuration exactly:

- 8 MiB SCTP receive buffer and RTOMax 3 s;
- ICE timeouts 3 s / 6 s with a 1 s keepalive;
- detached, ordered, reliable data channel;
- 32 KiB writes, with bufferedAmount backpressure at 4 MiB high / 1 MiB low.

The fixed port comes from `SetICEUDPMux(NewICEUDPMux(nil, udpConn))`, together with `SetIncludeLoopbackCandidate(true)`.
SDP goes through files in the run directory. Every `a=candidate` line is removed and replaced by one host candidate at the forwarder address: the desktop's offer advertises F2 and the phone's answer advertises F1.

**(b) pion-dc-tuned** is (a) plus the settings chosen by the search (variant J in `results/tune/tune.txt`):

- `SetSCTPMinCwnd(256 KiB)` and `SetSCTPFastRtxWnd(128 KiB)`;
- `SetSCTPRTOMin(200 ms)` and `SetSCTPRTOMax(1 s)`;
- `EnableSCTPZeroChecksum(true)`;
- the R0.2 buffers are kept: 8 MiB receive buffer, 32 KiB writes, 4 MiB / 1 MiB bufferedAmount;
- ICE timeouts 5 s / 10 s with a 500 ms keepalive. ICE therefore fails after 15 s of silence, the same as ice-quic;
- the same "switch on stale pair" binding-request handler as icequic, through `SetICEBindingRequestHandler`.

Search findings (1–3 trials each, at baseline 64 MiB, loss1, loss5 and rate20; rtt50 in every impaired case):

- Larger buffers (32–64 MiB receive buffer, 16 MiB high-water mark, 64 KiB chunks) cut baseline throughput from about 90 MiB/s to 23–57 MiB/s through self-induced loss.
- MinCwnd plus FastRtxWnd is the only lever that moves the loss results: loss1 went from 0.31 to 2.3 MiB/s at 128/64 KiB, and to 4.6 MiB/s at 256/128 KiB.
- MinCwnd 512 KiB collapsed rate20 to 1.09 MiB/s, so 256 KiB was chosen.
- CwndCAStep had no measurable effect.
- Unordered delivery was not used. It would need sequence numbers and reassembly in the application to keep the byte-stream semantics.

**(c) ice-quic** uses the `icequic` package. The pion/ice v4.4.10 agent shares the fixed UDP socket through a UDPMux and gathers host candidates only. The bench replaces the offer's candidates with the forwarder address.

- On top of ICE: quic-go v0.61.0 runs over `*ice.Conn`, wrapped as a `net.PacketConn` that always presents one stable peer address. QUIC therefore never sees a migration.
- TLS 1.3 uses ephemeral Ed25519 certificates and ALPN `arr-r03`.
- Authentication is mutual: the server requires a client certificate, and both sides pin the peer's SPKI SHA-256 from the signaled Offer.
- QUIC config: stream windows 16 MiB initial / 64 MiB max, the same for the connection; KeepAlive 1 s; MaxIdleTimeout 15 s; one bidirectional stream.
- ICE config: 5 s / 10 s / 500 ms keepalive. SwitchOnStale is 1 s: if the selected pair has received nothing for 1 s and an authenticated binding request arrives on another pair, the agent selects that pair. This is what survives REBIND.

API (`icequic/icequic.go`):

```go
type Offer struct { Ufrag, Pwd string; Candidates []string; SPKI string }   // JSON: ufrag,pwd,candidates,spki_sha256
type Config struct { STUNURLs []string; PacketConn net.PacketConn; NetworkTypes []ice.NetworkType;
    CandidateTypes []ice.CandidateType; IncludeLoopback bool; DisconnectedTimeout, FailedTimeout,
    KeepaliveInterval, CheckInterval, SwitchOnStale time.Duration; Certificate *tls.Certificate;
    QUIC *quic.Config; ExtraAgentOptions []ice.AgentOption }
func DefaultQUICConfig() *quic.Config
func NewPeer(cfg Config) (*Peer, error)
func (p *Peer) LocalOffer(ctx context.Context) (Offer, error)
func (p *Peer) Dial(ctx context.Context, remote Offer) (*Session, error)   // desktop: ICE controlling + QUIC client
func (p *Peer) Accept(ctx context.Context, remote Offer) (*Session, error) // phone: ICE controlled + QUIC server
func (p *Peer) Agent() *ice.Agent
func (p *Peer) PairSwitches() int64
func (p *Peer) Close() error
type Session struct { Conn *quic.Conn; Stream *quic.Stream /* + unexported */ }
func (s *Session) NetConn() net.Conn
func (s *Session) TLSConnectionState() tls.ConnectionState
func (s *Session) ExportKeyingMaterial(label string, context []byte, length int) ([]byte, error)
func (s *Session) SelectedPair() string
func (s *Session) PairSwitches() int64
func (s *Session) Close() error
func HostCandidate(addr netip.AddrPort) (string, error)
func GenerateCertificate() (tls.Certificate, error)
func SPKIHash(c *x509.Certificate) string
const ALPN = "arr-r03"
```

Dial writes a 4-byte preamble (`ARR3`) on the new stream so that Accept returns as soon as the stream exists.
STUN is supported through `Config.STUNURLs`; srflx candidates are added automatically when URLs are set. The bench uses host candidates only.

**(d) iroh** is iroh 1.7.0 with `presets::Minimal`, `RelayMode::Disabled` and `clear_ip_transports().bind_addr(<fixed>)`.

- The desktop reads the phone's `EndpointAddr` from a file and replaces its addresses with `{Ip(F1)}`. The EndpointId is kept.
- One bi-stream, 256 KiB writes.
- Flow-control windows are raised to 64 MiB (`stream_receive_window`, `receive_window`, `send_window`) to match ice-quic. Stock windows (1.25 MB per stream) gave 10.7 MiB/s at rtt100 and 3.1 MiB/s at rtt300, against 96 and 43 MiB/s with 64 MiB windows. See `results/raw/extra-iroh-stock.jsonl`.

### Bypass prevention

All four candidates show p2d bytes forwarded by udpem ≥ 1.02× the payload received in every run (`SUMMARY.md`, "Forwarder accounting"). No run bypassed udpem.

- **Go candidates:** they know only the forwarder addresses, because every candidate is replaced in signaling.
- **iroh:** iroh 1.7.0 always runs QUIC NAT traversal (QNT) and advertises its bound `127.0.0.1:<port>`. It cannot be switched off: `max_remote_nat_traversal_addresses` ignores values below 8 (`iroh-1.7.0/src/endpoint/quic.rs:542-551`), and bound non-unspecified sockets become local direct addresses (`src/socket.rs:1981-1983`).
  - Without a guard, at rtt50 the client opened a direct path to 127.0.0.1:41002 and udpem saw only 12 KB of a 64 MiB transfer. This was a smoke test before the main runs.
  - `shim/nodirect.so`, loaded with LD_PRELOAD in iroh processes only, drops UDP datagrams addressed to the peer's real port (`ARR_DENY_DST`). It typically dropped 9–11 holepunch packets per run, and counts are recorded per run.
  - This models the real topology, where the peer's host address is unreachable across NATs.

## Metrics

- Protocol: the desktop writes an 8-byte length. The phone streams that many ChaCha8 bytes (Go: `math/rand/v2` ChaCha8; Rust: `rand_chacha`), then their SHA-256. The desktop verifies the trailer and also regenerates the stream after timing.
- Capped runs: the received prefix is verified against the regenerated stream.
- `connect_ms`: spawn of both processes until the stream is usable on both sides. It includes file signaling, ICE, DTLS/SCTP or QUIC.
- `transfer_ms`: request sent until the last byte or the cap.
- CPU (user+sys) and peak RSS come from the child's rusage (`ProcessState.SysUsage()`, `ru_maxrss`). The receiver also reports CPU at the end of the transfer, before verification.
- Resilience: per-100 ms receive bins plus udpem event timestamps. `survived` means no transport error, and a 1 s window after the event carries ≥50% of the pre-event goodput. `recovery_ms` is the event end until that window starts. `time_to_death_ms` is the event start until the transport error.

## Scenarios

There are 3 trials per scenario. udpem's seed is `1000*trial + scenario_index`, the same for every candidate.

| Scenario | udpem flags | Size / cap |
|---|---|---|
| baseline | none | 256 MiB / 60 s |
| rtt100 | `--delay 50ms` | 256 MiB / 12 s |
| rtt300 | `--delay 150ms` | 256 MiB / 12 s |
| loss1 / loss5 / loss10 | `--delay 25ms --loss 0.01/0.05/0.10` | 256 MiB / 12 s |
| burst | `--delay 25ms --ge-p 0.0045 --ge-r 0.222` (mean 1.99%, mean burst 4.5 packets) | 256 MiB / 12 s |
| rate20 | `--delay 25ms --rate 20M --queue-ms 100` | 256 MiB / 12 s |
| blackout5 / blackout20 | rate20 + `--blackout-at 2s --blackout-for 5s/20s --sched-after-bytes 524288` | 17 s / 32 s cap |
| rebind | rate20 + `--rebind-at 2s --sched-after-bytes 524288` | 12 s cap |

The caps are shorter than the suggested 30 s, to keep the matrix at about 9 minutes per trial; goodput is reported over the cap. The full matrix took 27 minutes for 3 trials.

## Reproduce

```bash
cd /projects/sandbox/r03/bench/transport
export GOTOOLCHAIN=local
export CARGO_HOME=/projects/sandbox/r02/bench/iroh/.cache/cargo-home
export CARGO_TARGET_DIR=/projects/sandbox/r03/bench/transport/.target

# build
mkdir -p bin
go build -o bin/ ./cmd/...                                   # bin/udpem bin/tbench bin/orch
(cd iroh && cargo build --release --offline) && cp .target/release/iroh-bench-r03 bin/
gcc -O2 -shared -fPIC -o bin/nodirect.so shim/nodirect.c -ldl

# forwarder unit tests
go test -count=1 -v ./udpem

# pion-dc-tuned parameter search (about 5 minutes; variant J was chosen)
R="rbuf=8388608,chunk=32768,high=4194304,low=1048576,rtomin=200ms,rtomax=1s,zerocsum=1"
./bin/orch -cands "" -trials 1 -scenarios baseline,loss1,loss5,rate20 -size $((64<<20)) -cap 8s \
  -variants "J=$R,mincwnd=262144,fastrtx=131072;K=$R,mincwnd=524288,fastrtx=262144" \
  -out results/tune/tune-repro.jsonl -logs results/tune/logs-repro

# full matrix: one trial per command (about 9 minutes each)
for t in 1 2 3; do ./bin/orch -trials $t -out results/raw/runs.jsonl -logs results/logs; done
./bin/orch -cands iroh-stock -trials 1 -scenarios rtt100,rtt300 -out results/raw/extra-iroh-stock.jsonl -logs results/logs/extra
python3 summarize.py                                          # writes results/SUMMARY.md

# one run by hand (3 shells, or background them)
./bin/udpem --delay 25ms --loss 0.01 --stats /tmp/u.json &
./bin/tbench -cand ice-quic -role desktop -listen 127.0.0.1:41001 -advertise 127.0.0.1:41012 -sig-dir /tmp/sig -size 67108864 -cap 15s &
./bin/tbench -cand ice-quic -role phone   -listen 127.0.0.1:41002 -advertise 127.0.0.1:41011 -sig-dir /tmp/sig
# Android cross-build check
GOOS=android GOARCH=arm64 CGO_ENABLED=0 go build -ldflags=-checklinkname=0 -o android/tbench-android-arm64 ./cmd/tbench
```

`./bin/orch -recompute results/raw/runs.jsonl` re-derives the resilience fields from the raw bins and events.
