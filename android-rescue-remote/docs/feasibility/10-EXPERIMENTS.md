# 10. Simulated experiments

Part of the [feasibility package](README.md). All three experiments are **SIMULATED**: loopback only (`127.0.0.1`), synthetic data, mock devices, temporary self-generated certificates and random one-use tokens. They are **not** physical-device, emulator or real-network results and must not be cited as such. Pending physical tests are in the [validation plan](09-PHYSICAL_VALIDATION_PLAN.md).

Environment of the recorded runs: macOS on Apple silicon, Python 3.15.2, OpenSSL 3.5.10, 2026-12-23. The scripts use only the standard library and the `openssl` command. Compatibility with Python 3.9, which Local lists as its minimum, was not tested.

Safety properties of the scripts: they bind only to `127.0.0.1`; scratch files go under `$FEAS_SCRATCH` or the system temp directory and are deleted on exit; no real token, key or device data is used or printed; synthetic data is at most 16 MiB (E3) and 8 MiB (E1), well under the 100 MB budget set for the host.

## How to run

From the repository root:

```bash
cd android-rescue-remote/docs/feasibility/experiments
python3 -B exp_existing_relay_properties.py
python3 -B exp_e2e_blind_relay.py
python3 -B exp_chunked_resume.py
```

Optional: point scratch at a folder you will delete, for example `export FEAS_SCRATCH="$PWD/../../../../.feasibility-scratch"`. Each script exits 0 when every check passes. `_feas.py` holds shared helpers (certificate generation, the blind relay, pinned TLS contexts).

## E1. Existing relay properties

Script: [`experiments/exp_existing_relay_properties.py`](experiments/exp_existing_relay_properties.py). It imports the **unmodified** `relay/relay_server.py` and runs it on loopback with a temporary certificate and registry.

Recorded result (8 of 8 checks):

```text
PASS wrong token refused
PASS same token accepted for role=agent (no separate endpoint credentials)
PASS second agent registration silently replaces the first
PASS revocation refuses new handshakes
PASS revocation does not end the already-active tunnel
PASS 100 idle unauthenticated TLS connections held; real client still served  [no per-IP or global cap observed]
PASS 8 MiB crosses relay byte-exact
INFO loopback-only: 207.1 MB/s, two TLS legs, one process; not a network figure
PASS relay operator can read tunnelled bytes after TLS termination
```

(The relay logs `invalid or oversized handshake` warnings when the script closes its idle sockets. That is expected.)

What it supports:

- Findings 5 to 9 in the [assessment](02-CURRENT_IMPLEMENTATION_ASSESSMENT.md#5-technical-debt-and-defects-in-remote): one credential for both roles, silent replacement, revocation that does not end live tunnels, no pre-authentication cap, relay reads plaintext.
- Check 6 shows 100 idle sockets were accepted at once. It does not show how many the relay can hold, nor that they are held for any length of time. The code review ([relay_server.py:236-240](../../relay/relay_server.py)) is the evidence for "no cap".
- Check 9 taps the relay's own copy loop, as a relay operator could. It shows a relay operator reads what flows through, which follows from TLS termination. It is not an attack on the relay.

What it does not show: any behavior of the Android app, real TLS pinning (the test client skips verification on purpose), real network throughput. The 207 MB/s figure is two TLS legs inside one Python process on one machine.

## E2. End-to-end mutual TLS through a blind relay

Script: [`experiments/exp_e2e_blind_relay.py`](experiments/exp_e2e_blind_relay.py). A small blind relay in `_feas.py` pairs two connections by a one-use id, then splices bytes. A mock Mac (TLS client) and a mock phone (TLS server) run mutual TLS 1.3, each pinned to the other's temporary certificate.

Recorded result (8 of 8 checks):

```text
PASS round trip through relay
PASS TLS 1.3 negotiated end to end  [TLSv1.3]
PASS relay tap holds no plaintext marker  [7359 bytes observed]
PASS relay tap shows TLS records only  [first bytes 160301]
PASS replayed rendezvous id refused  [ERR session_used]
PASS impostor Mac certificate rejected by phone  [SSLCertVerificationError]
PASS relay-in-the-middle with its own certificate rejected by Mac
PASS pins are 64-hex fingerprints
```

What it supports: [ADR-2](04-ARCHITECTURE_OPTIONS.md#adr-2-blind-relay-with-end-to-end-mutual-tls-13-and-pinned-self-generated-keys) and threats T2, T3, T5, T6 in the [threat model](06-THREAT_MODEL.md#threats-and-controls). Python's `ssl` can do pinned mutual TLS 1.3 with no CA.

What it does not show: Android's TLS stack, Android Keystore keys used as TLS client certificates, the pairing proof (not implemented in the script), fingerprint-word comparison, relay limits, or behavior on real networks. The certificates are RSA 2048 for convenience. A product would choose its own key type.

## E3. Chunked, resumable transfer over a flaky relay

Script: [`experiments/exp_chunked_resume.py`](experiments/exp_chunked_resume.py). A mock phone serves a synthetic in-memory file (16 MiB by default; `--mib` up to 64) in 256 KiB chunks through E2's channel. The relay drops every connection at about 40%. The Mac client keeps a ledger, reconnects through a fresh one-use id, resumes, checks each chunk hash and the whole-file hash, and publishes with `os.link` so an existing name is never overwritten. A second run changes the source between sessions.

Recorded result (7 of 7 checks):

```text
PASS first session interrupted by relay drop  [6815744 bytes before drop]
PASS second session resumed and verified  [9961472 bytes re-requested]
PASS published file equals source
PASS re-sent overhead under 2 chunks  [0.00% extra]
INFO loopback-only: 125.9 MB/s incl. TLS, one drop and handshake (not a network figure)
PASS existing destination not overwritten  [name-in-use]
PASS changed source restarts from zero  [16777216 bytes]
PASS result matches the new version only
```

What it supports: capability rows C3, C4, C6 and threat T9. It shows the chunk-ledger idea, a source-generation token and no-clobber publication are enough to avoid corrupt or spliced results in a simulation, with at most one chunk of rework.

What it does not show: Android file reads, scoped storage, throughput on real links, memory on a phone, interaction with Local's actual journal and receipt code, or the effect of Doze and network changes. The "generation token" is a mock string. The real one must come from Android file metadata and its adequacy is untested.

## Experiments considered and not run

| Idea | Why not |
| --- | --- |
| Build the Android app, or run it on an emulator | No Android SDK or Gradle is installed, and installing them was excluded by the brief |
| Real relay on a VPS, Oracle or Cloudflare | No account, purchase or deployment allowed |
| Measure carrier NAT behavior, Doze or vendor task killers | Needs physical phones and networks. See the validation plan. |
| Throughput over real networks | Same |
| Python 3.9 compatibility of the scripts | Only the system Python 3.15 was used. Re-run on 3.9 in M2. |
| Run the Local test suite | Done once at the end for the repository check, recorded in the [handoff](12-HANDOFF.md#repository-checks) |
