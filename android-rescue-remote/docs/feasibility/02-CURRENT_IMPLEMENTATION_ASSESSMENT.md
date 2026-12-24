# 2. Current implementation assessment

Part of the [feasibility package](README.md). Live GitHub state was read on 2026-12-23 through the public REST API and `git ls-remote`: no open pull requests; `dev` and this branch's base are `7209f44`; `main` is `29bd1317`; tag `v3.1.0` is `ab2d211`; releases `v3.1.0` (published 2026-12-22) and `v3.0.0` exist. Issue #71 tracks the v3.1.0 release.

## 1. The two products and their rules

| | Android Rescue Local | Rescue Bridge (Remote) |
| --- | --- | --- |
| Role | macOS loopback workspace and CLI over ordinary authorized ADB | Self-hosted relay, Mac bridge, Android APK that tunnel raw ADB bytes |
| Released | v3.1.0, unsigned app and portable zip | Nothing released. Prototype. |
| Code size | about 6.6k lines in `rescue_app/` plus a 2.7k-line engine `android_rescue.py`; 110 test methods | 661 Python lines, 536 Java lines |
| Rules that matter here | [Local AGENTS](../../../android-rescue-local/AGENTS.md) and [root AGENTS](../../../AGENTS.md): no relay capabilities, no internet-facing ADB, keep identity, generation, path confinement, redaction, loopback and per-launch token | [Remote AGENTS](../../AGENTS.md): visible service, `START_NOT_STICKY`, no boot start, TLS with pinning by default, never publish port 5555 |

Conflict to resolve: the root rule says "Do not add ... new relay capabilities to Local" and Local [SECURITY](../../../android-rescue-local/docs/SECURITY.md) says it "is not a remote access service, relay, internet-facing ADB exposure or persistent backdoor". The recommended design keeps every one of those true for the **relay** (it stays in Remote) and for **inbound exposure** (Local opens no listening port beyond its existing loopback server). It adds an **outbound client** transport. That still changes the wording of those documents, so it needs an explicit owner decision (O1 in the [handoff](12-HANDOFF.md#open-decisions)).

## 2. What exists in Remote (CODE unless stated)

| Part | Behavior | Where |
| --- | --- | --- |
| Relay | asyncio TCP/TLS server. First line is a JSON hello with `v`, `role`, `device_id`, `token`. Roles `agent`, `client`, `status`. Pairs one agent with one client, then copies bytes both ways in 128 KiB chunks. | `relay/relay_server.py:26`, `:236-275`, `:167-177` |
| Credentials | Registry JSON holds SHA-256 of a 256-bit token per device. One token serves all three roles. Read from disk on every authentication. | `relay/relay_server.py:49-52`, `relay/rescue_admin.py:56-60` |
| TLS | Server minimum TLS 1.2. Clients verify by system trust or by pinning the leaf certificate SHA-256. Mac side: any `tlsVerify` value other than `system` disables CA verification, and the pin is checked only when the value is exactly `pin`. | `relay/relay_server.py:284-285`, `mac/rescue_mac.py:26-31,42-46` |
| Phone service | Foreground service type `connectedDevice`, notification with a **Turn off** action, `START_NOT_STICKY`, no boot receiver. Reconnect backoff 2 s doubling to 30 s. Read timeout 25 s then `PING`. After `PREPARE`, connects to local `127.0.0.1:5555` and copies bytes. | `BridgeService.java:51-64, 68-125, 78, 85-110` |
| Phone storage of config | AES-256-GCM with an Android Keystore key, `allowBackup=false` | `SecureStore.java:26-58`, `AndroidManifest.xml:11` |
| Phone TLS | `pin` mode installs a trust-all manager and then compares the leaf SHA-256 after the handshake; `system` mode enables hostname checking | `TlsUtil.java:28-60` |
| Mac bridge | Loopback listener on `127.0.0.1:15555`, one local connection at a time, optional `adb connect` and `scrcpy` launch | `mac/rescue_mac.py:78-110, 142-155` |
| Operations | Systemd example unit; admin CLI to initialise the relay certificate, add, list and remove devices | `relay/rescue-bridge.service.example`, `relay/rescue_admin.py:34-100` |

## 3. What is implemented, tested, simulated and physically verified

| Capability | Implemented | Automated tests | Simulated | Physically verified |
| --- | --- | --- | --- | --- |
| Local: connection manager, identity, copy, receipts, resume, Share, APK install, terminal | Yes (CODE) | Yes, 110 test methods under `android-rescue-local/tests/` run in CI on macOS and Linux | Yes, stateful ADB simulator ([STATEFUL_SIMULATION](../../../android-rescue-local/docs/STATEFUL_SIMULATION.md), [PERFORMANCE](../../../android-rescue-local/docs/PERFORMANCE.md)) | **Partly.** The owner reported successful physical copying on the corrected baseline ([architecture note](../../../android-rescue-local/ARCHITECTURE.md#current-validation-summary), [owner comment](https://github.com/suraj-singh12/android-rescue-bridge/issues/38#issuecomment-7674623670)). v3.1.0 Share, install and Mac ADB physical checks are listed as outstanding in [ACCEPTANCE_69](../../../android-rescue-local/docs/ACCEPTANCE_69.md#outstanding-physical-checks). Owner acceptance did not record individual physical results ([tracker](../../../docs/programme/PROGRAMME_TRACKER.md#v310-release-preparation)). |
| Local over a Remote endpoint | Not designed | No | No | **No.** Local's architecture note calls the composition "outside current validated scope" ([ARCHITECTURE](../../../android-rescue-local/ARCHITECTURE.md#purpose-and-boundaries)) |
| Remote relay, admin CLI, Mac bridge | Yes | No committed tests. CI only compiles the Python files and checks launcher syntax ([ci.yml:104-115](../../../.github/workflows/ci.yml)) | Yes, historical: 300 KB and 100 KB round trips, token rejection, status ([VALIDATION](../../VALIDATION.md)). Re-run here as [E1](10-EXPERIMENTS.md#e1-existing-relay-properties). | No |
| Remote Android APK | Source only | None | None | **No.** The APK was never compiled in the record ([VALIDATION](../../VALIDATION.md#validation-record), [ARCHITECTURE](../../ARCHITECTURE.md#operational-limits-and-readiness)). The wrapper is incomplete and the AGP 9.4.0 and Gradle 9.6.0 versions are unverified. |

## 4. Reusable components

| Component | Reuse for Internet | Notes |
| --- | --- | --- |
| Local `ConnectionManager` state machine and generation counter (`rescue_app/connection.py`) | **Reuse, extend** | Add a provider notion and Internet-specific states. The generation concept already retires stale work. |
| Operation scheduler, cancellation, journal (`operations.py`) | **Reuse as is** | Cancellation today kills a process group; a socket-based transport needs a cooperative cancel hook. |
| Reviewed-transfer admission, journal, receipts, no-clobber publish (`transfer_api.py`, `transfers.py`, `transfer_worker.py`) | **Reuse, behind a source interface** | The worker pulls with `adb.pull_one` today (`transfer_worker.py:242,282`). It needs a source abstraction. |
| Category catalog, generation-bound selection (`catalog.py`, `storage.py`) | **Reuse** | Storage listing uses shell `find -print0`, `stat`, batched metadata. A companion must return the same shapes. |
| Outbound review (Share) (`outbound.py`, `outbound_worker.py`) | **Defer** | 19 ADB call sites in the worker. Not first release. |
| Loopback web UI, Basic and Power modes, connection panel | **Reuse** | Add one connection option and state names. No redesign. |
| Remote relay | **Replace** with a blind relay | See [options](04-ARCHITECTURE_OPTIONS.md). |
| Remote phone service skeleton (foreground service, notification, stop, `START_NOT_STICKY`) | **Reuse the pattern** | Rewrite the service body. |
| Remote `SecureStore` Keystore pattern | **Reuse** | Add asymmetric keys. |
| Remote admin CLI | **Retire for the companion**, keep for the legacy tunnel | Pairing replaces `add-device`. |

Seam size: `Adb` or `Adb(` is referenced in 8 Local modules (counts by `grep`: `outbound_worker.py` 19, `storage.py` 12, `outbound.py` 4, `advanced.py` 3, and 1 to 2 in five others). The transfer path is the narrow part; Share and install are the wide part.

## 5. Technical debt and defects in Remote

All CODE unless stated. Items 1 to 4 were already listed by the maintainers in [ARCHITECTURE](../../ARCHITECTURE.md#operational-limits-and-readiness); items 5 to 12 are new in this review. SIM marks those reproduced in [E1](10-EXPERIMENTS.md#e1-existing-relay-properties).

| # | Finding | Evidence | Severity for Internet use |
| --- | --- | --- | --- |
| 1 | `add-device` writes the registry before it validates the certificate pin | `rescue_admin.py:61-67` | Low |
| 2 | `init-relay` guard checks key and cert, not the registry | `rescue_admin.py:37-46` | Low |
| 3 | Mac TLS mode is not validated. Any unknown value means no verification and no pin. | `rescue_mac.py:26-31,42` | High if mistyped |
| 4 | No Android TLS handshake timeout other than the 10 s connect timeout | `BridgeService.java:76`, `TlsUtil.java:50` | Low |
| 5 | One credential for both roles. The Mac-side token can register as the phone. SIM | `relay_server.py:49-54,251-258`, E1 check 2 | High |
| 6 | A second registration for a device silently replaces the first agent, including an active tunnel | `relay_server.py:141-150`, E1 check 3 | Medium |
| 7 | Revocation affects new handshakes only. A live tunnel continues. SIM | `relay_server.py:49-52`, `README.md` revoke section, E1 checks 4 and 5 | High |
| 8 | No pre-authentication limit on concurrent connections or per-source rate. 100 idle sockets were held with no refusal. SIM | `relay_server.py:236-240,290`, E1 check 6 | Medium |
| 9 | The relay terminates TLS and then handles plaintext ADB. The legacy `tcpip` transport is itself unencrypted and unauthenticated for integrity (DOC: AOSP). SIM | `relay_server.py:167-177`, E1 check 8 | High |
| 10 | `bridge_client` awaits network writes to a client while holding the relay-wide lock, so a non-reading authenticated client can stall other sessions | `relay_server.py:178-190` | Low. INF, not reproduced. |
| 11 | `ONLINE` means a socket is registered. A silently dead phone connection can appear online until the OS drops it. The relay sets `SO_KEEPALIVE` but has no application timeout for waiting agents. | `relay_server.py:76-82,104-137`; ARCHITECTURE states ONLINE is not tested ADB | Medium. INF |
| 12 | Network switch recovery relies on the next write or the 25 s read timeout. The README promise of automatic reconnection after switching Wi-Fi and mobile data is **not verified**. | `BridgeService.java:78,91-97`; no `ConnectivityManager` callback exists | Medium. INF. See [physical plan P-N3](09-PHYSICAL_VALIDATION_PLAN.md#networks) |

## 6. Unsupported assumptions in Remote

| Assumption | Why it is weak | Evidence |
| --- | --- | --- |
| `adb tcpip 5555` exists and survives | Needs USB and a computer. Resets on reboot on some builds. Android 11 and later offer Wireless debugging on a random TLS port, which the phone app cannot start or discover through this code. | README "Important Android limitation"; DOC: AOSP `adb_wifi.md` |
| `connectedDevice` is the right foreground service type | Android defines it for Bluetooth, NFC, IR, USB or network interaction with an external device. The manifest declares `CHANGE_NETWORK_STATE` with a comment that it satisfies the runtime prerequisite. Works for a sideloaded app. Not an accurate fit. | `AndroidManifest.xml:6-7`; DOC: foreground service types |
| Self-signed pinning on port 8443 works everywhere | Many corporate, hotel and school networks allow outbound 443 only | INF. [P-N4](09-PHYSICAL_VALIDATION_PLAN.md#networks) |
| Both ends can always reach the relay | Needs a fixed, reachable host | README Part B |
| The ADB RSA key authorization is enough | ADB's authentication has no channel binding to the relay path; an in-path relay sees and can inject plaintext | DOC: AOSP; INF for injection |
| Android build works | AGP 9.4.0 and Gradle 9.6.0 unverified; wrapper incomplete | ARCHITECTURE |

## 7. Documentation statements that are inaccurate or overstated

The brief says to record these here and not to edit the originals.

| Document | Statement | Issue |
| --- | --- | --- |
| [Remote README](../../README.md), "Persistence behavior" | The service "automatically reconnects across ordinary Internet/Wi-Fi/mobile-data changes" | Reconnect happens after a socket error or the 25 s read timeout. Unverified on devices (finding 12). |
| [Remote README](../../README.md), "Security notes" 7 | ADB RSA authentication "still protects `adbd`" | True for authorization. It gives no confidentiality or integrity on the legacy TCP transport, and it is not bound to the relay path. |
| [Remote ARCHITECTURE](../../ARCHITECTURE.md), "Connection protocol" | "One active tunnel per device is supported" and replacement "including an active one" | Correct, but a stolen token can use the replacement to kill a live session (finding 6). |
| [Local ARCHITECTURE](../../../android-rescue-local/ARCHITECTURE.md#purpose-and-boundaries) | "Compatibility with a separately established Rescue Bridge endpoint is preserved in principle" | Never exercised. Local needs hardware serial, build fingerprint and model from `getprop`. These would arrive through an ADB tunnel, so identity could work, but nothing records that it does. |
| [Remote VALIDATION](../../VALIDATION.md) | "Java source files passed structural/truncation checks" | No compile. The record is accurate that the APK was not built, but "structural" is not a build. |

## 8. Keep, refactor or replace

| Piece | Decision | Reason |
| --- | --- | --- |
| Relay (`relay_server.py`) | **Replace** with a blind rendezvous relay | Authentication, roles and TLS termination all differ. Size is small (325 lines), so little is lost. The standard-library asyncio choice is kept. |
| Admin CLI | **Retire for new flow**, keep the file for the legacy tunnel | Pairing replaces shared tokens. |
| Mac bridge | **Replace** with a Local transport provider | It exists to give `adb` a TCP endpoint. The companion needs a file-protocol client. |
| Android service | **Refactor**: keep lifecycle and notification, rewrite the connection body and add the file service | The lifecycle choices match Remote's AGENTS rules and Android documentation. |
| Whole prototype | **Retain as reference and legacy lab tool, do not extend, do not ship by default** | It is the only record of the visible-service design. Its ADB tunnel stays useful to an expert on a trusted relay. |

Evidence for the replacement choice is findings 5 to 9, SIM E1 and E2, and the capability analysis in the [matrix](03-CAPABILITY_MATRIX.md).
