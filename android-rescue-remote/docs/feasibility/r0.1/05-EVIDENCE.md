# R0.1-5. Experiments and test evidence

Part of the [R0.1 addendum](README.md). Four new experiments, run once each on 2026-12-23 on the owner's Mac (macOS 27.3, Apple silicon). R0's [E1 to E3](../10-EXPERIMENTS.md) are unchanged and were not re-run (no code they test changed). Scripts are in [`experiments/`](experiments/); raw output in [`experiments/results/`](experiments/results/).

**Labels.** SIM = loopback or single host, synthetic data, never physical. **NET** = a small probe from this one Mac to a public service (X1 and X2 only); it says nothing about phones, carriers or other networks. **No PHYS evidence exists in R0.1.** No phone, emulator, Android build or provider account was used.

## How to run

From the repository root (`android-rescue-bridge/`). X1 and X4 need only Python 3 and `openssl`. X2 needs the official `dumbpipe` binary. X3 needs a scratch virtual environment with aiortc (Python 3.11 or newer):

```bash
export TMPDIR="$PWD/.feasibility-scratch"; mkdir -p "$TMPDIR"
E=android-rescue-remote/docs/feasibility/r0.1/experiments
python3 -B $E/exp_stun_nat_probe.py                       # X1, sends 4 STUN requests per family
python3 -B $E/exp_pairing_tls.py                          # X4

# X2: download the official release (macOS arm64), then run. Sends about 1 MiB of random bytes
# through n0's public development relay. Run only on a network you are allowed to use this way.
mkdir -p .feasibility-scratch/dp && cd .feasibility-scratch/dp
curl -sSL -o dp.tgz https://github.com/n0-computer/dumbpipe/releases/download/v0.40.4/dumbpipe-v0.40.4-darwin-aarch64.tar.gz
tar xzf dp.tgz && cd ../..
DUMBPIPE=.feasibility-scratch/dp/dumbpipe python3 -B $E/exp_iroh_dumbpipe.py

# X3
/opt/homebrew/bin/python3.12 -m venv .feasibility-scratch/venv
.feasibility-scratch/venv/bin/pip install aiortc
.feasibility-scratch/venv/bin/python -B $E/exp_webrtc_datachannel.py
.feasibility-scratch/venv/bin/python -B $E/exp_webrtc_datachannel.py --real-interfaces

rm -rf .feasibility-scratch                               # when finished
```

Scratch, downloads and the virtual environment (about 105 MB for aiortc and its dependencies, 2.6 MB for dumbpipe) stay inside `.feasibility-scratch/` and were deleted before the commit. The folder is not in `.gitignore`; do not `git add` it. `dumbpipe` prints its secret key to stderr; the script never prints it.

## X1. STUN, NAT mapping and IPv6 presence (NET)

Script: [`exp_stun_nat_probe.py`](experiments/exp_stun_nat_probe.py). Result: [`x1_stun_nat_probe.txt`](experiments/results/x1_stun_nat_probe.txt).

```text
host has an IPv6 route/address toward the internet: True
host IPv6 source address is global (not ULA/link-local): True
IPv4: servers answered 2/2  (stun.cloudflare.com=ok, stun.l.google.com=ok)
IPv4: mapped address equals local address (no NAT on path): False
IPv4: mapped address in CGNAT range 100.64.0.0/10: False
IPv4: mapped address is private (double NAT upstream): False
IPv4: same mapped address+port seen by both servers (endpoint-independent mapping): True
IPv6: servers answered 2/2  (stun.cloudflare.com=ok, stun.l.google.com=ok)
IPv6: mapped address equals local address (no NAT on path): True
IPv6: same mapped address+port seen by both servers (endpoint-independent mapping): True
```

Shows: on this Mac's network at that moment, UDP egress and both public STUN servers worked over IPv4 and IPv6; IPv4 mapping was endpoint-independent (the property UDP hole punching needs); IPv6 had no NAT. Addresses and ports are not printed or stored.
Does not show: any other network, any phone or carrier, CGNAT behaviour, inbound reachability, filtering behaviour of the NAT (only mapping behaviour was tested), or that a peer can reach this Mac.

## X2. iroh through the official `dumbpipe` binary (NET)

Script: [`exp_iroh_dumbpipe.py`](experiments/exp_iroh_dumbpipe.py). Result: [`x2_iroh_dumbpipe.txt`](experiments/results/x2_iroh_dumbpipe.txt). Binary: dumbpipe v0.40.4 macOS arm64, archive SHA-256 `5d445cc123d9d615ae12f0e2a8e98d256cbc0692ff43b44d7418df6abccb6a77` as downloaded (no checksum is published with the release, so this is a record, not a verification).

```text
PASS listener printed a connect ticket
PASS 1 MiB synthetic file byte-exact through iroh QUIC  [27.6s incl. connect, 37 KiB/s]
PASS connect by ticket for key A gets nothing from a listener with key B
```

Shows: a QUIC connection by endpoint id completes and moves bytes correctly with default settings, no account, no card. A ticket for one key is not answered by a listener holding another key.
Does not show: which path carried the bytes (relay or direct; not observed), throughput on any other network, behaviour on Android, or any property of iroh's cryptography beyond what its documents state. **Observation, not a finding:** an earlier attempt with a 4 MiB file did not finish within 90 s (about 1.4 MB arrived in the first manual 40 s attempt). Together with the 37 KiB/s figure this is consistent with the documented per-connection rate limit on the public relays (DOC), but the cause was not isolated. Two processes on one host did not form a fast direct path in that time. One run on one network is not a measurement.

## X3. WebRTC data channel with pinned fingerprints (SIM)

Script: [`exp_webrtc_datachannel.py`](experiments/exp_webrtc_datachannel.py). Results: [`x3_webrtc_datachannel.txt`](experiments/results/x3_webrtc_datachannel.txt), [`x3b_webrtc_real_interfaces.txt`](experiments/results/x3b_webrtc_real_interfaces.txt). aiortc 1.18.0, aioice 0.15.1, Python 3.12.16 (Homebrew) in a scratch venv.

```text
PASS Q1 channel opens when both pinned fingerprints match
PASS ICE candidate types gathered (no STUN/TURN configured)  [host]
PASS only the loopback address appears in the SDP
PASS Q3 16 MiB file byte-exact over data channel  [11.2 MB/s loopback, aiortc pure Python, not a network figure]
PASS Q3 same serve()/fetch() code byte-exact over plain TCP  [461 MB/s loopback, plaintext, ...]
PASS Q1 swapped fingerprint refused by pin check
PASS Q1 impostor phone refused by Mac pin check
PASS Q2 DTLS refuses certificate that differs from SDP fingerprint  [ice=completed conn=failed]
```

Throughput on earlier runs of the same script was 9.5 MB/s; take "about 10 MB/s" as the order of magnitude.

Shows (Q1) both endpoints can reject a swapped or impostor fingerprint before any data flows, so signaling and relays need no trust; (Q2) DTLS itself fails when the real certificate differs from the SDP fingerprint (ICE completed, connection failed); (Q3) one transport-agnostic file protocol runs unchanged over a data channel and over TCP.
Does not show: NAT traversal (host candidates on loopback only, no STUN or TURN), libwebrtc or libdatachannel behaviour, persistent certificates on Android (aiortc has no public API for it; the script sets a private attribute, flagged as a shortcut), packet loss, or throughput over a network.

**X3b, `--real-interfaces`.** With this Mac's real adapters (IPv4 LAN address and global IPv6 addresses) and no STUN, aiortc opened the channel 0 of 6 times in the committed run, 5 of 6 in an earlier run, and in an unpinned debug variant 1 time out of 3 attempts. Cause unknown (the debug variant with aiortc's default configuration, which adds a public STUN server, also stalled). Treat this as a warning that aiortc's ICE on a dual-stack Mac is not yet reliable in this set-up and must be investigated in M2 before aiortc is chosen for the Mac side. It is not evidence about WebRTC in general.

## X4. Corrected pairing and session flow (SIM)

Script: [`exp_pairing_tls.py`](experiments/exp_pairing_tls.py), reusing R0's unchanged blind relay. Result: [`x4_pairing_tls.txt`](experiments/results/x4_pairing_tls.txt). Python 3.15.2, OpenSSL 4.1.1. Design: [pairing and transport](03-PAIRING_AND_TRANSPORT.md).

```text
PASS 1 pairing completes with a phone key the Mac had never seen
PASS 1 both screens show the same short string  [8 digits]
PASS 1 relay tap holds no certificate bytes or secret
PASS 2 burned rendezvous id refused  [ConnectionError:ERR session_used]
PASS 3 wrong invite secret rejected by Mac
PASS 4 relay-in-the-middle certificate refused by phone pin  [pin mismatch]
PASS 5 leaked-invite attacker passes the proof but the short strings differ
PASS 6 paired phone gets a mutual TLS 1.3 session
PASS 6 unpaired key refused in session phase
PASS 6 revoked phone key refused at once on the next session
PASS 7 stdlib ssl exposes no TLS exporter (RFC 5705/8446) ...  [python 3.15.2, OpenSSL 4.1.1]
```

Shows: the mismatches M1 to M10 in the design document were real and the corrected flow closes them in simulation, using TLS 1.3 from the standard library, HMAC-SHA-256 and SHA-256 only.
Does not show: Android, Keystore keys as TLS client keys, a real relay, human behaviour, short-string strength, live-session revocation, or a cryptographer's review. Check 7 records a fact about this one Python build; it is not a claim about other builds.

A correction to the experiment during the run: the first version of check 4 passed for the wrong reason (the rogue server did not consume the relay line, so the handshake died with a connection reset). It was changed to require the specific `pin mismatch` outcome.

## Summary of what has and has not been proven

| Question | Status |
| --- | --- |
| Does the corrected pairing flow work and close the R0 mismatches? | SIM only (X4) |
| Can authenticated transport be independent of the file protocol? | SIM only (X3 for two transports; QUIC not tested) |
| Can signaling be untrusted with pinned DTLS fingerprints? | SIM only (X3) |
| Do public STUN servers answer and what NAT mapping does this Mac have? | NET, one network (X1) |
| Does iroh work with default settings and no account? | NET, one run, throughput 37 KiB/s on an unobserved path (X2) |
| Is there a free relay fit for production? | **Not proven.** No relay was run. Cloudflare Workers and Durable Objects were not deployed. |
| Direct-connection success rate on phone networks | **Unknown.** No phone, no carrier network. |
| Android build of any candidate | **Not attempted.** |
| Are Cloudflare Free quotas enough for a bounded relay? | Arithmetic only (INF); CPU limit conflict unresolved |
| Is the cryptographic design sound? | **Not reviewed.** |

## Experiments considered and not run

| Idea | Why not |
| --- | --- |
| Deploy a Worker and Durable Object relay | Account creation and deployment were out of bounds; needs a human (gate G3) |
| Tor onion service test | Needs a Tor binary and traffic to the volunteer network, beyond the probe allowance |
| aioquic or QUIC Python experiment | Time; iroh covers the QUIC question at the transport level, and Android is the open question |
| libdatachannel build | No compiler toolchain beyond the system compiler was set up; Android NDK absent |
| Android emulator or phone | No SDK installed, none allowed |
| Re-run of R0 E1 to E3 | No R0 code changed |
