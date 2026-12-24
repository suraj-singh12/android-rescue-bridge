# Working on the R0.2 connectivity prototype

Scope: this directory only. It is an isolated qualification prototype. Do not wire it into Android Rescue Local or the ADB-tunnel Rescue Bridge, and do not ship it.

## Invariants

- Read-only recovery. The protocol op set is closed (`hello`, `list`, `get`, `ping`). Never add write, delete, install, shell, ADB or permission-changing operations.
- Every path carries mutually authenticated TLS 1.3 with the phone key pinned from the invite. Never trust the relay or the WebRTC DTLS layer for authentication.
- Owner approval is explicit, per desktop key, with the SAS shown. A session binds to the first approved desktop, expires at its TTL and is revocable at once.
- No custom cryptography. Use the Go standard library (TLS 1.3, Ed25519, SHA-256, HKDF).
- The relay is opaque and bounded: no storage of payload, per-room byte and lifetime caps, message size cap, credit-based flow control.
- Durable Object `webSocketMessage` must stay synchronous. An `await` before forwarding reorders the stream (found in R0.2, see `docs/DECISIONS.md`).
- Synthetic data only. Never present simulation results as physical-device evidence.
- Zero-cost boundary: no accounts, deployments, paid services or billing from agent runs.

## Checks

```bash
go vet ./... && go test ./... && go test -race ./...
(cd relay-worker && npm ci)   # required for relay tests; they skip without workerd
go build -o bin/ ./cmd/... && ./bin/arr-qualify --quick --out /tmp/arr-quick
```

Record new evidence with `arr-qualify` and summarize with `scripts/summarize.py`; update `docs/TEST_REPORT.md` rather than duplicating numbers elsewhere.
