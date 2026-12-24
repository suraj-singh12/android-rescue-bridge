# R0.2 prototype architecture

## Components

| Component | Role | Code |
|---|---|---|
| Phone agent | Owner-started session. Serves owner-selected folders read-only. Approves one desktop. Enforces TTL and revocation. | `internal/phone` |
| Desktop client | Connects on any path, authenticates the phone by pin, downloads with resume, verifies SHA-256, saves without overwriting. | `internal/desktop` |
| Secure layer | Ephemeral Ed25519 identities, TLS 1.3 configs, SAS, invite encoding | `internal/secure` |
| Protocol | Length-prefixed frames inside TLS. Ops: `hello`, `list`, `get`, `ping`. | `internal/proto` |
| P2P path | Pion WebRTC data channel, ICE with public STUN, complete-SDP exchange | `internal/transport/webrtc.go` |
| Relay path | WebSocket to a Cloudflare Worker + SQLite Durable Object "room" | `internal/transport/relay.go`, `relay-worker/src/index.js` |
| Path selection | Desktop races both paths. Phone listens on both. | `internal/transport/connect.go` |

On Android the phone agent's file access would use Storage Access Framework tree URIs granted by the owner. The prototype uses `os.Root` over synthetic host directories with the same confinement semantics: no `..`, no absolute paths, no symlink escapes.

## Session lifecycle

1. **Start.** The owner selects folders and a lifetime (default 30 min). The phone creates an ephemeral key and a 128-bit invite secret.
2. **Invite.** `ARR1-<base64url>` contains the phone key fingerprint (SHA-256 of SPKI), the secret, the expiry and the relay URL. The relay room ID is `HKDF-SHA256(secret, "arr-r02 relay route v1")`, so the relay never learns the secret.
3. **Connect.** The desktop opens a path (below) and runs TLS 1.3 as the client. It pins the phone key from the invite and presents its own ephemeral key.
4. **Authenticate.** The desktop sends `hello{secret, name}` inside TLS. A wrong secret is refused without prompting the owner. Five wrong secrets end the session.
5. **Approve.** For the first desktop, the phone shows the desktop name, its key's short fingerprint and a 6-digit SAS. The SAS comes from TLS keying-material export, so it is bound to this exact TLS session. The owner compares the SAS with the helper by voice and approves. Denial ends the session.
6. **Bind.** Only the approved desktop key may reconnect for the rest of the session. Reconnects do not prompt again.
7. **Transfer.** `list` and `get` within approved scopes. `get` supports an offset for resume. The source identity (size and mtime) must match the first attempt; otherwise the transfer restarts from zero.
8. **End.** Expiry or revocation closes live connections at once and refuses new ones with an authenticated `expired` or `revoked`. The phone keeps answering reconnects for 10 s after revocation (`--linger`), because the in-band close notice can be stuck behind flow control.

## Paths

### Direct (preferred)

- Pion WebRTC v4.2.30 with one reliable, ordered data channel, detached and wrapped as a byte stream with `bufferedAmount` back-pressure.
- ICE uses UDP with free public STUN (Cloudflare or Google) and no TURN.
- Offer and answer each carry a complete candidate set. Gathering is bounded at 3 s. This removes the "candidates never exchanged" failure class (see [R01_ROOT_CAUSE.md](R01_ROOT_CAUSE.md)).
- Tuning: SCTP receive buffer 8 MiB (default 1 MiB) and RTO max 3 s (default 60 s). ICE disconnected after 3 s, failed after 6 s.

### Relay (fallback, zero-cost candidate)

- WSS to `/v1/{sig|data}/{route}?role={phone|desktop}` on a Worker. The Worker routes to one Durable Object per route.
- `sig` sockets carry the WebRTC offer/answer. `data` sockets carry opaque binary frames, which are the endpoints' TLS records.
- **Bounds:**
  - 1 MiB message cap.
  - Per-room data budget, default 4 GiB.
  - Room lifetime, default 1 h.
  - 1 MiB signaling budget, separate from the data budget.
  - One socket per role and kind.
  - Nothing is stored except a creation time and a byte counter (one row per 64 MiB).
- **Hibernation API:** waiting rooms cost no duration. Keepalive `ping` is answered by `setWebSocketAutoResponse` without waking the object.
- **Single-use pairing:** each data socket pairs at most once, by pair ID. A reconnecting endpoint never lands in a stale stream.
- **Flow control:** the receiver acknowledges consumed bytes. The sender keeps at most `Window` bytes in flight (default 4 MiB) and advertises its window at connect. The relay therefore never buffers more than a window per direction.
- **Coalescing:** one writer goroutine packs queued TLS records into messages of up to 256 KiB. This cuts per-message overhead and Free-plan request use about 16-fold compared with one message per 16 KiB TLS record.

### Path selection

- The desktop starts both paths at once.
- If P2P connects first, it wins.
- If the relay connects first, the desktop waits up to 1.5 s (grace period) for P2P, then uses the relay.
- After a P2P failure, the grace period is skipped for 60 s, so relay reconnects take about 100 ms.
- The phone keeps one waiting relay data socket and one signaling socket open, and answers every offer.
- Because a P2P attempt needs the relay for signaling, a manual copy-paste signaler is the fallback when the relay is unreachable or out of quota.

## Integrity and safety on the desktop

- Partial data lives in `<dest>/.arr-partial/<key>.part` with a metadata file. Resume re-hashes the existing prefix.
- At `End`, size and SHA-256 must match the phone's whole-file hash, which the phone computes while reading. On mismatch the part file is quarantined and nothing is published.
- **Publishing:** the file is published with `link(2)`, which fails rather than replaces. If the name exists, `name (1).ext` and so on are tried. On filesystems without hard links, exclusive create plus copy is used.
- **Liveness:**
  - Both endpoints wrap connections in a progress watchdog (6–15 s).
  - The desktop pings every 2 s.
  - Dead paths are detected even when the transport is silent.

## Not implemented (deliberately, for this gate)

- **Android app:** no UI, SAF integration or foreground-service build. The Go core cross-compiles for `android/arm64` (evidence in `evidence/android-build`) but was never run on a device.
- **Network-change trigger:** there is no proactive reconnect on a network-change event. Detection relies on timeouts, about 6–7.5 s in simulation.
- **IPv6:** ICE is restricted to UDP over IPv4, for deterministic simulation.
- **Production relay:** not deployed and no Cloudflare account exists. See [CLOUDFLARE_RELAY.md](CLOUDFLARE_RELAY.md).
