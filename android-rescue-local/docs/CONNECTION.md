# Connection architecture and operator flow

Android Rescue Local centralizes connection behaviour in `rescue_app.connection.ConnectionManager`. Product features must not make independent assumptions about whether a device is connected.

## State machine

```mermaid
stateDiagram-v2
    [*] --> no_device
    no_device --> detecting: scan/start
    detecting --> no_device: no rows
    detecting --> authorization_required: unauthorized row
    detecting --> connection_failed: ADB failure / ambiguous devices
    authorization_required --> connecting: operator selects/retries
    pairing_required --> connecting: wireless endpoint available
    connecting --> connected: intended device answers shell round-trip
    connecting --> authorization_required: phone prompt pending
    connecting --> unresponsive: row exists but shell fails
    connecting --> connection_failed: connect/verification failure
    connected --> unresponsive: bounded health check fails
    connected --> reconnecting: device row disappears
    reconnecting --> connected: same verified device returns
    reconnecting --> connection_failed: bounded retries exhausted
    connected --> device_mismatch: stable identity changes
    device_mismatch --> connecting: operator explicitly selects correct device
    connected --> disconnected: operator disconnects
    unresponsive --> connecting: operator retry/recovery
    disconnected --> connecting: operator reconnects
    connection_failed --> connecting: operator retry
```

`connected` means more than an `adb devices` row or a successful process exit code. The selected serial must answer a bounded shell round-trip. Stable identity fields (`ro.build.fingerprint`, `ro.serialno` when available, and model) are retained for active-operation comparison.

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

Monitoring polls `adb devices -l` and performs bounded health checks. USB removal, wireless interruption, phone restart, Mac sleep/wake and ADB process failures move through explicit states instead of leaving stale “connected” labels. Automatic reconnection is bounded (three attempts with backoff). After exhaustion the state is **connection failed** with a manual recovery action.

Active operations must call `validate_active_device(serial)` at meaningful boundaries. If a different physical device appears or stable identity no longer matches, the state becomes **device mismatch**. The application must never silently move in-progress acquisition to another device.

## Error classes and operator meaning

| State | Meaning | Practical recovery |
| --- | --- | --- |
| no device | ADB sees no usable device | connect USB, enable debugging, check cable/network |
| authorization required | phone has not trusted this Mac | unlock phone and approve prompt |
| pairing required | wireless pairing/endpoint setup incomplete | pair once, then connect endpoint |
| unresponsive | row exists or shell round-trip fails | reconnect cable/network, restart ADB only if operator chooses |
| reconnecting | selected device disappeared and bounded recovery is active | wait or restore transport |
| connection failed | bounded recovery exhausted or command failed | follow diagnostics and reconnect manually |
| device mismatch | identity no longer matches active work | stop operations and select the intended original device |

## Security boundaries

- Only ordinary authorized ADB commands are used.
- Android authorization prompts cannot be bypassed.
- Pairing secrets remain in Android/ADB storage; application metadata stores no pairing secret.
- Diagnostics redact visible serials before export.
- Wireless ADB is local-network operation only; the product does not expose ADB to the internet.
