# Decision records — R0.3

These continue R0.2's D-01…D-22 (`connectivity-r02/docs/DECISIONS.md`). R0.2 decisions stand unless superseded here.

| ID | Decision | Status | Rationale and evidence |
|---|---|---|---|
| D-23 | **Direct transport: ICE (pion/ice) + QUIC (quic-go)**. Supersedes D-04 (Pion data channel). | Accepted | Identical-condition comparison (TRANSPORT_SELECTION.md): 1.9× throughput, 2.6× less CPU and 2.5× less memory than the R0.2 stack; survives NAT rebinding; needs only free STUN |
| D-24 | **iroh not selected** (supersedes D-19's R0.3 experiment) | Accepted | Best raw performance, but NAT traversal needs an iroh relay with UDP. That is not available at ₹0 (n0 relays: hobby only; Workers has no UDP). It would also add a second native stack. |
| D-25 | **No inner TLS on the direct path:** QUIC's TLS 1.3 carries the same session identities, pins and SAS exporter (`secure.Channel`). Refines D-01. | Accepted | Removes double encryption. Security properties are unchanged and checked by the same tests. |
| D-26 | **Parallel QUIC lanes** (≤ 4, one ICE pair, separate congestion control) for multi-file recovery; 1 lane on the relay | Accepted | ≈ 4× goodput at 1–10 % random loss; neutral at a 20 Mbit/s bottleneck. Resolves the R0.2 loss weakness without a custom congestion controller. |
| D-27 | **Network change:** the Android callback drops paths, redials and sends `moved` through the relay room. The desktop keeps a hibernation-friendly control socket and yields it during dials. Implements D-21. | Accepted | Resume after a network switch fell from 6.9–7.6 s to 0.87–1.5 s |
| D-28 | **Go core in the app via gomobile**, Java UI, plain framework APIs | Accepted | Reuses the tested core, one native library (8.1 MB AAR), no Kotlin/JNA. The protocol is identical to the desktop's. |
| D-29 | **SAF through detached read-only file descriptors**; grants not persisted | Accepted | Read-only by construction. Access ends with the session or process. |
| D-30 | **minSdk 31 retained** | Proposed to revisit | Was chosen for a Java exporter API that the Go core no longer needs. Lower to 29 after physical validation. |
| D-31 | **Foreground service type dataSync** with `onTimeout` handling; session ≤ 2 h | Accepted | User-visible, time-bounded; Android 15's 6 h/day limit is not reached |
| D-32 | **Relay admission tokens** held by the relay operator (helper); phone needs none | Accepted | Blocks generic use of the relay by strangers. Supports the helper-operated relay model (D-18). |
| D-33 | **Quota governor at 80 % of Free limits, counting incoming messages 1:1**; fail closed on error | Accepted | Stays below the platform's own hard stop. Conservative given community reports that enforcement may not apply the 20:1 ratio. |
| D-34 | **Relay deployment disabled** (fail-closed guard) | Accepted, owner gate | Official terms could not be read (HTTP 403); permitted use is unconfirmed |
| D-35 | **Desktop test client in Go**, cross-compiled for macOS arm64/amd64 | Accepted | Same core as the phone; no cgo; never run on a Mac here |
| D-36 | **Test-signed release APK with a public test key** | Accepted (prototype only) | Installable for acceptance tests. Must never be distributed. |
