# 7. Product integration, user journeys and lifecycle

Part of the [feasibility package](README.md). Everything here is a proposal for review. Local's visual identity, Basic and Power modes, navigation and review-before-copy flow stay as they are in [USER_GUIDE](../../../android-rescue-local/docs/USER_GUIDE.md).

## 1. System view

```mermaid
flowchart TB
    subgraph LocalApp[Android Rescue Local, on the Mac - unchanged identity and UI]
        UI[Loopback web UI: Basic and Power]
        CM[ConnectionManager: state, identity, generation]
        SCH[Operation scheduler and journal]
        TR[Reviewed transfers: admission, receipts, no-clobber publish]
        CAT[Catalog and storage browse]
        SRC{Source interface - new}
        ADB[ADB source: today's Adb engine]
        NET[Internet source: outbound client - new]
        UI --> CM
        UI --> CAT
        UI --> TR
        CAT --> SRC
        TR --> SRC
        SCH --> TR
        CM --> SRC
        SRC --> ADB
        SRC --> NET
    end
    ADB -->|USB or local Wi-Fi| Phone1[Phone with authorized debugging]
    NET -->|outbound TLS, rendezvous| Relay[Blind relay - Remote area]
    Relay -->|outbound TLS| App[Rescue Companion app - Remote area]
```

New items are marked. Nothing in the loopback server, token, Host and Origin checks changes. The Mac opens no listening port for Internet use.

## 2. Component responsibilities

| Component | Lives in | Responsibility | New or reused |
| --- | --- | --- | --- |
| Loopback web UI | Local | Basic and Power workspaces, connection panel, Activity | Reused. One new connection option and new status text. |
| `ConnectionManager` | Local `rescue_app/connection.py` | Selected device, readiness, identity, `connection_generation`, bounded recovery | Extended with a provider notion and the Internet states below |
| Scheduler and journal | Local `operations.py` | Bounded workers, cancel, interruption records | Reused. Needs a cancel hook that closes a socket. |
| Reviewed transfers | Local `transfer_api.py`, `transfers.py`, `transfer_worker.py` | Review tokens, immutable scope, receipts, no-clobber publication | Reused. The worker reads through the source interface instead of `adb pull`. |
| Catalog and browse | Local `catalog.py`, `storage.py` | Generation-bound selection, 50-row pages, coverage state | Reused. Needs the same row shape from the phone. |
| **Source interface** | Local, new small module | `list`, `stat_batch`, `walk(category)`, `read_range`, `hash`, `cancel`, identity, coverage notes | New. The seam described in [assessment §4](02-CURRENT_IMPLEMENTATION_ASSESSMENT.md#4-reusable-components). |
| **ADB source** | Local | Wraps today's `Adb` | Reused behind the interface, no behavior change. This is the compatibility guard. |
| **Internet source** | Local | Pairing records, outbound relay connection, mutual TLS, frame client, resume ledger | New, standard library only |
| **Blind relay** | Remote `relay/` (new file, existing one retained) | Rendezvous and splice, limits, counts-only logs | New |
| **Companion app** | Remote `android/` (new module or app) | Invite, pairing, scope UI, file service, foreground service, notification, session log | New. Reuses the lifecycle pattern of `BridgeService`. |
| Legacy tunnel | Remote | ADB bytes through the old relay | Retained as is. Not part of the first release. |

Boundary rules:

- Local never contains relay server code, never listens for Internet connections, and never starts ADB over Internet.
- Remote never imports Local. The wire protocol is the only contract, and it is documented and versioned in Remote.
- Business logic that decides what is safe to write on the Mac (review, receipts, naming, no-clobber, resume rules) exists once, in Local.
- Business logic that decides what the phone may expose (scope, canonical paths, session limits) exists once, in the app.

## 3. What Local must change (for the integration milestone, not now)

Counted from the current code. Grep of `Adb` and `Adb(` shows 8 modules, with the largest in `outbound_worker.py` (19, deferred) and `storage.py` (12).

| Area | Change |
| --- | --- |
| Source interface | Define and implement the ADB version first. Prove the full existing suite is unchanged. Only then add the Internet version. |
| Identity | New identity class "enrolled key". Local's UI and case metadata say which class. Strict serial rules stay for ADB. |
| Connection states | See §4. |
| Cancel and timeouts | Socket sources need cooperative cancel and bounded waits, as Local requires bounded waits for ADB. |
| Docs | Amend the statements in [SECURITY](../../../android-rescue-local/docs/SECURITY.md), [ARCHITECTURE](../../../android-rescue-local/ARCHITECTURE.md) and [AGENTS](../../../android-rescue-local/AGENTS.md) that say Local is not a remote access service. Owner decision O1. |
| Tests | Reuse the stateful simulator pattern: a mock Internet phone built from the E2 and E3 scripts. |

## 4. Connection lifecycle

States extend the existing machine in [CONNECTION.md](../../../android-rescue-local/docs/CONNECTION.md#state-machine). Names reuse its vocabulary where possible.

```mermaid
stateDiagram-v2
    [*] --> not_paired
    not_paired --> invite_pending: operator adds Internet device
    invite_pending --> awaiting_phone_approval: phone opened invite and connected
    awaiting_phone_approval --> paired: both humans approved
    invite_pending --> not_paired: invite expired or cancelled
    paired --> waiting_for_phone: operator selects device
    waiting_for_phone --> connecting: phone owner started a session
    connecting --> connected: mutual TLS ok, key matches, scope received
    connecting --> identity_mismatch: key or build changed
    connected --> reconnecting: network lost
    reconnecting --> connected: same key returns, new generation
    reconnecting --> disconnected: retry budget spent
    connected --> session_ended: phone stopped, time limit, idle limit
    session_ended --> waiting_for_phone: phone owner starts another
    paired --> revoked: either side revokes
    connected --> revoked: either side revokes
    revoked --> [*]
```

Rules carried over from Local: only `connected` permits new device work; each reconnect creates a new `connection_generation`; losing a generation interrupts its operations; retry needs the original verified identity and a fresh review; nothing replays automatically.

## 5. Failure handling

| Failure | What the Mac shows | What happens | Evidence |
| --- | --- | --- | --- |
| Relay unreachable | "Cannot reach the relay" with address and last success time | Bounded retries with backoff, then stop. No fallback to another path. | design |
| Phone offline or app not running | "Waiting for the phone owner to start access" | No retry storm. The operator can message the owner. | design |
| Wrong key or tampered path | "This is not the paired phone" | Close, no data read, log a redacted event | SIM E2 checks 3 and 4 |
| Network switch on the phone | "Reconnecting" with a countdown | New TCP and TLS session, resume from the verified chunk | SIM E3 for resume, INF for the phone side |
| Phone owner stops, or the OS stops the service | "Stopped by the phone" | Active operations become interrupted, not failed. Retry remaining needs a new session. | DOC for user stop |
| Time limit reached | "Session time ended" | Same as stop. The phone offers Extend only on the phone. | design |
| Source file changed during or between sessions | Item marked changed | Restart that item from zero, never splice (SIM E3). Local's `source-changed` status applies. | SIM E3 |
| Name already exists on the Mac | "Name in use", file kept | No overwrite (SIM E3, matches Local) | SIM E3 |
| Incomplete coverage (Selected photos, no All files access, `Android/data`) | Partial-coverage banner and the existing acknowledgement | Start needs acknowledgement | design, DOC |
| Hash mismatch | Item failed, kept retryable | `.part` file is removed or quarantined by the existing worker rules | SIM E3 path for the check |

## 6. User journeys

### 6.1 Mac operator

1. Open Android Rescue Local. On the connection screen choose **Internet** next to USB and Wi-Fi.
2. **Add phone.** The app shows an invite as a QR code, a link and a typed code, plus the expiry (15 minutes by default). The operator sends it to the phone owner through a channel they trust.
3. The screen shows "Waiting for the phone". When the phone connects it shows four words. The operator asks the phone owner to read theirs aloud, and confirms they match.
4. The device appears as a named, paired Internet phone with its model and build. The identity chip says it is an Internet phone.
5. When the owner starts access, the state changes to Connected. Quick Rescue, Files and Transfers behave as for USB, with a banner naming the scope the owner granted and any coverage limit.
6. Review and copy work exactly as before: explicit review, Start copy, receipts, resume. Cancel works.
7. When the session ends, results stay in Transfers and Activity. **Retry remaining** waits for the next session.
8. **Forget this phone** removes the pin and closes any session.

### 6.2 Phone owner

1. Install the Rescue Companion (a signed APK, from the link the operator trusts). Android asks to allow installs from this source. The app shows its signing fingerprint for comparison.
2. Open the invite. The app names the Mac and shows four words. The owner reads them to the operator and taps **Approve** if they match.
3. To help, tap **Allow access**. Choose what to share: categories (photos, documents, downloads), or chosen folders, and a duration. Grant Android's All files access if the owner wants documents included. The app explains in one sentence what that means.
4. A persistent notification says that access is on, who is connected, and shows **Stop**. The app screen shows the same and the amount transferred.
5. **Stop** ends it at once. So does swiping the app away from the Task Manager. Access also ends when the time is up.
6. In Settings: see paired Macs, **Forget** one, see the session log (start, stop, scope, bytes; never file names).

### 6.3 What the Mac user never sees

Relay addresses are shown only on an Advanced page and in diagnostics (redacted by default). Keys are never shown, only words and fingerprints.

## 7. Basic and Power modes

- Basic shows the Internet option as a card with plain text. No relay terms.
- Power shows the same plus the session details (key fingerprint, RTT, throughput, reconnect count) and relay settings.
- Terminal and screen tools are hidden for an Internet phone, with a short note "Needs USB or local Wi-Fi".
