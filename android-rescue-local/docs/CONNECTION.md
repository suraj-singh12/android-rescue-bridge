# Connection architecture and operator flow

Android Rescue Local centralizes connection behaviour in `rescue_app.connection.ConnectionManager`. Product features must not make independent assumptions about whether a device is connected.

## State machine

```mermaid
stateDiagram-v2
    [*] --> no_device
    no_device --> authorization_required: unauthorized row
    no_device --> ambiguous: multiple online rows
    no_device --> connecting: operator selects
    ambiguous --> connecting: operator selects
    authorization_required --> connecting: selected row returns authorized
    pairing_required --> connecting: operator connects
    connecting --> connected: fresh transport and identity check succeeds
    connecting --> unresponsive: shell or transport check fails
    connecting --> identity_unverified: identity unavailable
    connecting --> device_mismatch: selected identity changed
    connected --> reconnecting: selected row disappears
    connected --> unresponsive: transport health check fails
    connected --> disconnected: operator disconnects
    reconnecting --> connecting: selected row returns
    unresponsive --> connecting: selected transport responds again
    identity_unverified --> connecting: new probe or explicit selection
    device_mismatch --> connecting: explicit selection or original identity returns
```

Preflight releases the connection lock during device enumeration and cancels the scanner on generation retirement. Each Phone Shell remains attached to the verified transport that created it. Retired raw output is available only under the original session generation. See [terminal lifecycle](OPERATIONS_TERMINAL.md#terminal-disconnection-rule).

Readiness requires a selected authorized row, a numeric ADB transport ID, a bounded shell response on that exact transport, and nonempty, non-placeholder hardware serial, build fingerprint and model. Automatic return requires exact equality of those three identity fields with the selected device’s last verified identity. Model, build and a reused network address supply insufficient identity on their own. An explicit **Connect** can establish a different target after fresh verification. A phone that cannot supply the required identity remains unavailable, including after explicit selection. Use current Android platform-tools that expose transport IDs.

## First-time USB flow

1. The operator installs platform-tools and connects the authorized phone by USB.
2. Android Rescue starts or uses the existing ADB server once; it does not repeatedly restart the server and does not disturb unrelated devices.
3. The phone must be unlocked and USB debugging enabled by the operator.
4. If Android shows an authorization prompt, the state is **authorization required** and the product explains that approval on the phone is mandatory.
5. If exactly one online device exists it may be selected; if several exist the operator chooses explicitly.
6. The intended device is verified using a bounded shell round-trip before work is allowed.

## First-time wireless flow

Android normally exposes separate pairing and connection endpoints. The pairing code is entered by the operator and passed to standard `adb pair`; Android owns the secret exchange. Pairing success does not imply a connected endpoint. The operator then uses the wireless-debugging connection endpoint shown by Android, and the resulting serial is verified like USB. No pairing keys or Android secrets are copied into application storage.

## Repeat connection

The manager stores only non-secret convenience metadata in the user's local application-support configuration: stable device fingerprint/serial where available, model, last endpoint and last-seen time. It does not store pairing keys or claim that authorization can be bypassed. USB devices that remain authorized normally reappear automatically. Wireless endpoints can change after router, Android or network restarts; in that case the operator may need the current endpoint shown by Android. Discovered mDNS rows are diagnostic hints, not proof of authorization.

## Interruption and recovery

The workspace uses one ConnectionManager monitor. Discovery runs every two seconds between bounded calls, with a health and identity check every eight seconds on an unchanged ready transport. Return, authorization, transport-ID change and manual Refresh trigger fresh verification immediately when their scan runs. Wireless recovery makes at most three bounded ADB connection attempts with backoff and keeps passively watching the selected endpoint afterward. If Android changes its endpoint, use the normal explicit Wi-Fi connection flow. Automatic recovery never adopts a different endpoint.

Manual Refresh and monitoring serialize their probes. Connect, pair and disconnect retire the old operator intent immediately. A late result from a retired intent is ignored. Each verified transport has a process-local `connection_generation`. Its loss, replacement or explicit reselection retires it before publishing another ready binding. The value is an opaque equality check, with gaps allowed, and resets when the local application restarts.

`GET /api/state` returns a coherent connection snapshot with `state`, `detail`, `devices`, `selected_serial`, `device_label` and `connection_generation`. Only `connected` permits new device work. Browser acquisition, scan and shell work is pinned to the verified transport. Screen control remains serial-scoped and is guarded at admission. Losing a generation ends its shells and interrupts its active operations. Explicit operation retry requires the original verified identity and retains the existing case-based retry behavior.

## Error classes and operator meaning

| State | Meaning | Practical recovery |
| --- | --- | --- |
| no device | ADB sees no usable device | connect USB, enable debugging, check cable/network |
| authorization required | phone has not trusted this Mac | unlock phone and approve prompt |
| pairing required | wireless pairing/endpoint setup incomplete | pair once, then connect endpoint |
| unresponsive | row exists or shell round-trip fails | reconnect cable/network, restart ADB only if operator chooses |
| reconnecting | selected device disappeared and bounded recovery is active | wait or restore transport |
| connection failed | discovery or connection command failed | follow diagnostics and reconnect manually |
| ambiguous | more than one authorized device and no selected target | select the intended device |
| identity unverified | the selected transport returned insufficient identity | check the device and current platform-tools, then select again |
| device mismatch | identity no longer matches active work | stop operations and select the intended original device |

The Basic Files workspace requests `GET /api/storage/folder?generation=…&path=…`. It returns the canonical readable folder, available roots, known row metadata and explicit partial status. The server checks the verified generation before and after enumeration. The Files scoped-search request also supplies its generation at admission.

## Security boundaries

- Only ordinary authorized ADB commands are used.
- Android authorization prompts cannot be bypassed.
- Pairing secrets remain in Android/ADB storage; application metadata stores no pairing secret.
- Diagnostics redact visible serials before export.
- Wireless ADB is local-network operation only; the product does not expose ADB to the internet.
