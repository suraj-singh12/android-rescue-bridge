# Decision records — R0.2

Status values: **Accepted** for the prototype and its qualification gate, **Proposed** pending owner input, **Deferred**. R0/R0.1 decisions could not be re-read because their packages were not in the workspace. The settled product constraints in the R0.2 brief were treated as binding:
- remote recovery is separate from Local;
- the owner approves explicitly;
- recovery is read-only;
- no remote ADB or shell;
- zero cost.

| ID | Decision | Status | Rationale and evidence |
|---|---|---|---|
| D-01 | **End-to-end layer independent of path:** TLS 1.3 with mutually pinned ephemeral Ed25519 keys inside every path. The relay and WebRTC DTLS are never relied on for authentication. | Accepted | One security model for direct and relayed paths, using only standard-library cryptography. Tests T1–T3 in THREAT_MODEL. Cost: double encryption on the direct path, part of Pion's ~30 s/GiB CPU. |
| D-02 | **Owner approval bound to a session SAS** (6 digits from TLS keying-material export), per desktop key. The session binds to the first approved key. | Accepted | Defeats invite interception or tampering when the code is compared by voice. Avoids a PAKE dependency. |
| D-03 | **Invite** = phone key pin + 128-bit secret + expiry + relay URL. Room ID = HKDF(secret). | Accepted | The relay cannot learn the secret. The invite works with any relay deployment (helper-operated or shared). |
| D-04 | **Direct engine: Pion WebRTC** for the prototype, behind a `net.Conn` transport interface | Accepted | MIT, very active, pure Go, cross-compiles to android/arm64. Standard ICE result transfers to other WebRTC stacks. |
| D-05 | **Zero-cost fallback: WSS relay on Workers Free + SQLite Durable Objects**, which also carries signaling | Accepted for prototype, **Proposed for deployment** (gates G2–G4) | Only zero-cost relay found that is not a hobby service. 100% of the simulated matrix. Terms question is open. |
| D-06 | **No TURN dependency** | Accepted | No verified card-free TURN. TURN/UDP reached 70% in simulation, the same as P2P plus relay minus UDP-blocked networks. |
| D-07 | **Complete-SDP exchange** (bounded 3 s gathering) instead of trickle | Accepted | Removes the R0.1-class defect where candidates are never exchanged. Costs up to 3 s when STUN is unreachable; trickle can be revisited with tests. |
| D-08 | **Path racing:** prefer direct within a 1.5 s grace after the relay is ready. After a direct failure, skip the grace for 60 s. | Accepted | Median connect 631 ms direct, 1,518 ms relayed (grace-bound). Relay reconnect after a cut fell from 13.8 s to about 100 ms. |
| D-09 | **Relay flow control:** credit window (default 4 MiB, advertised by the sender), acknowledgement at a quarter of the window, messages capped to the free window | Accepted | Relay memory is bounded per room. A small-window deadlock found in testing was fixed and has a regression test. |
| D-10 | **Relay write coalescing** into messages of up to 256 KiB | Accepted | Local relayed throughput went from 22 to about 200 MiB/s, and DO incoming messages fell about 16× (Free-plan requests). |
| D-11 | **Synchronous `webSocketMessage`** in the Durable Object | Accepted | An `await` reordered relayed TLS records (bad record MAC). Found and fixed in R0.2. |
| D-12 | **Single-use pairing** of relay data sockets by pair ID; replacement of stale sockets | Accepted | A reconnecting desktop previously paired with the phone's stale socket and lost about 14 s. |
| D-13 | **Separate signaling budget** from the data budget per room | Accepted | A spent data budget must not prevent negotiating a direct path. |
| D-14 | **Resume by offset** with a source identity check (size + mtime); whole-file SHA-256; `link(2)` no-clobber publish; quarantine on mismatch | Accepted | 1 GiB resumed at 40% on both paths with hashes verified. Planted files never modified. |
| D-15 | **Session defaults:** 30 min TTL; denial ends the session; 5 bad secrets end the session; 10 s authenticated refusal after revocation | Accepted | Revocation observed in 55–94 ms. The linger fixes a slow-path case where the close notice was stuck behind flow control. |
| D-16 | **Signaling not separately encrypted** | Accepted | The relay already sees endpoint IPs from its own connections. The SDP fingerprint is irrelevant because the inner TLS pin authenticates. Avoids custom cryptographic constructions. |
| D-17 | **Manual copy-paste signaling** as the relay-less fallback | Accepted | Restores direct paths when the relay is down or out of quota (simulated 3/3 on a port-restricted pair). |
| D-18 | **Helper-operated relay** as the default deployment model; a shared relay is optional | Proposed | Isolates quota and terms exposure. Owner decision. |
| D-19 | **iroh as the R0.3 direct-engine experiment** | Proposed | About 5× throughput and lower memory on loopback. Blocked on a zero-cost relay story. |
| D-20 | **IPv6 (UDP6) candidates** | Deferred | Likely improves direct success on mobile. Needs physical validation. |
| D-21 | **Proactive reconnect on Android network-change callbacks** | Deferred | Simulated change-to-resume is 7.0–7.5 s with timeout-based detection. A callback should cut it to about 1.5 s. |
| D-22 | **Goodput-aware path choice** (prefer the relay when the direct path is loss-limited) | Deferred | Simulated direct path: 0.38 MiB/s at 1% loss versus a TCP relay. Requires field data. |
