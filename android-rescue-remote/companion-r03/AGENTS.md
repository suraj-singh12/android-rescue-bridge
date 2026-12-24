# Working on the R0.3 Companion prototype

Scope: `android-rescue-remote/companion-r03/` only. This is a prototype at an acceptance gate. Do not integrate it into Android Rescue Local or the ADB-tunnel Rescue Bridge, and do not publish APKs.

## Invariants

- **Read-only recovery.** The closed op set is hello, list, get and ping. Never add write, delete, install, shell, ADB, accessibility, root or permission-changing paths.
- **Owner control.**
  - The owner approves explicitly, and must confirm the code.
  - The session is visible as a foreground notification with a countdown and Stop.
  - Sessions are time-limited (≤ 2 h), use `START_NOT_STICKY`, and have no boot receiver.
  - SAF grants are not persisted. The app requests no storage permissions; the manifest policy check enforces this.
- **Security.**
  - Mutually pinned TLS 1.3 on every path: QUIC on direct, TLS-over-relay otherwise.
  - The SAS comes from the TLS exporter.
  - No custom cryptography. Use Go's standard library; relay tokens are HMAC-SHA256.
- **Relay.**
  - Deployment stays disabled: `RELAY_ENABLED=0`, and `npm test` runs the deploy guard first.
  - `webSocketMessage` must stay synchronous.
  - Desktops need admission tokens.
  - The governor fails closed.
- **Data and spend.**
  - Synthetic data only.
  - ₹0: no accounts, deployments, paid services or billing.
  - Never present simulation or host-build results as device evidence.

## Checks

```bash
(cd relay-worker && npm ci && npm test)
(cd core && go vet ./... && go test ./... && go test -race ./...)
(cd android && . scripts/env.sh && scripts/build-apk.sh ../core)
```
