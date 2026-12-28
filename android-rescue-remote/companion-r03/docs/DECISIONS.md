# Decision records through R0.8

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
| D-37 | **R0.4: keep ICE + QUIC.** No review finding is a transport defect. | Accepted | `SECURITY_REVIEW_R04.md` |
| D-38 | **R0.4: supported Go toolchain pinned** (`go 1.26.0`, `toolchain go1.26.12`); vulnerable `x/net` and `x/crypto` upgraded; other modules unchanged | Accepted | Go 1.25.1 was out of support, with 42 standard-library vulnerabilities affecting the code (SR-12). Changes kept minimal: quic-go, pion and gomobile are unchanged and have no known vulnerabilities. |
| D-39 | **R0.4: the helper's client shows the code before the owner decides** (`desktop.Config.OnSAS`) | Accepted | The approval ritual depends on it (SR-01) |
| D-40 | **R0.4: phone lane cap 3 + 1**; desktop scope names are one plain path component; relay accepts canonical tokens only | Accepted | SR-03, SR-05, SR-07 |
| D-41 | **R0.4: physical acceptance uses the debug APK and a relay on the helper's Mac, LAN only.** The release TEST-key APK waits for G2/G3. | Accepted (prototype only) | Release builds accept only `wss://`; deploying a relay needs G2 and G3. The local relay needs no account and involves no Cloudflare service. |

## R0.6 · 27 December 2026

| ID | Decision | Scope and reason |
|---|---|---|
| D-42 | Separate human and transport deadlines | Only extend the first Hello response. The [elapsed test](../preserved-evidence-r06/QUALIFICATION.md) reproduced early disconnection. |
| D-43 | Two private messages for direct assisted recovery | Reuse ICE and QUIC without central rendezvous, port setup or a service account. Short-lived manual exchange trades automatic reconnect for independence from hosted signaling. |
| D-44 | Narrow D-29 for explicit My Devices only | Retain read grants and one pinned key across sessions. Require fresh local authorisation to open each visible window. No boot listener. See [review](../preserved-evidence-r06/SECURITY.md). |
| D-45 | Retain local relay for tests and personal prototype | Node restricts access to loopback workerd. Private LAN setup remains an explicit limitation. No public Workers file relay assumed. |
| D-46 | Verify before resuming or publishing | Check fixture and APK hashes, separate blocked checks, use bounded retries and exclusive atomic publication. Keep diagnostics out of the ordinary journey. |

## R0.7 · 27 December 2026

| ID | Decision | Scope and reason |
|---|---|---|
| D-47 | Sealed public mailbox for discovery and signalling; ntfy protocol, ntfy.sh default | No account, terms allow anonymous use within limits, open-source server for local qualification and self-hosting. Only small sealed messages, never file data. [Comparison](../preserved-evidence-r07/CONNECTIVITY.md) |
| D-48 | Keys from HKDF over the pairing secret with both pins as salt; AES-256-GCM; Ed25519 signatures with the pinned device keys; 128-bit topics rotating daily | Standard library only. The operator cannot read, forge or link days. Supersedes nothing; TLS pinning on the data path is unchanged. |
| D-49 | JobScheduler persisted 15-minute check-in instead of a resident service | Restored after reboot and first unlock without a boot receiver; power-efficient; honours Doze unless the owner sets battery use to Unrestricted. Presence at most hourly, requests re-posted hourly while waiting, to stay far below 250 messages per day. |
| D-50 | Serve in a dataSync foreground service when Android allows a background start; otherwise host the same visible window in the job | Always shows a notification with Stop. No exemption is requested by the app; the owner may choose Unrestricted. |
| D-51 | Separate explicit consent record and debug package `.r07` | R0.6 grants are never reinterpreted. Installs beside R0.6 because the R0.6 debug signing key was not archived. Release manifest unchanged. Narrows the R0.6 "no boot permission" invariant for debug only (`RECEIVE_BOOT_COMPLETED` is required by `setPersisted`). |
| D-52 | Never widen scope: serve authorised ∩ still granted ∩ requested folders; deny approval prompts in ongoing mode | Revocation by Android or the owner takes effect at the next check-in. |
| D-53 | Emergency stop code shown once at consent; 90-day consent period | Ends ongoing recovery from any computer if the trusted Mac is lost, without the Mac knowing the code. |
| D-54 | Preventive copy is a Mac-initiated incremental job; the phone enforces Wi-Fi and charging preferences | Reuses recovery; no sync engine, no deletion propagation, no cloud storage. Changed files are saved as new versions. |
| D-55 | No internet file fallback; local relay stays a LAN test tool | No zero-cost operator explicitly permits file relaying without an account. Unsupported networks are stated, not hidden. Port mapping (R7-3) and owner-provided push (FCM or UnifiedPush) are the next options. |

## R0.8 · 28 December 2026

| ID | Decision | Scope and reason |
|---|---|---|
| D-56 | Dual-stack ICE: gather UDP6 (and TCP6 with TCP); offer order srflx/prflx, global IPv6 host (no ULA), IPv4 host, others; duplicates removed | The R0.7 failures come from destination-dependent IPv4 mappings ([diagnosis](../preserved-evidence-r08/CONNECTIVITY.md#why-r07-failed)). A global IPv6 address behind a stateful firewall avoids them: 7/8 R0.7 cells connect in simulation. Largest gain of R0.8. |
| D-57 | Router port mapping on the Mac only: PCP, then NAT-PMP, plus UPnP IGD, standard library; parallel probe about 2.5 s, 5-minute backoff; mapped only during a window and removed after; non-public external addresses ignored | Defeats a symmetric phone NAT when the Mac's router has a public IPv4 address (symmetric and symmetric-CGNAT cells connect). Phones are on carrier networks that never offer mappings. `--no-portmap` disables it. |
| D-58 | ICE-TCP: the Mac offers a passive `TCPMux` per window when port mapping is on; the phone uses active TCP candidates | Lets a UDP-blocked phone reach a Mac with a mapped or public TCP port. Loopback-verified only (vnet has no TCP). |
| D-59 | Opt-in store-and-forward of small files through ntfy attachments. Needs the phone owner's consent and the job flag. AES-256-GCM with a derived attachment key, job and file label as additional data, signed ciphertext hash; phone-enforced budgets (1.5 MiB chunks, 16 MiB per 3 h, 96 MiB and 120 messages per day, 64 MiB per file, 5 s pacing). Narrows D-55 and the "no file data in the mailbox" invariant for debug builds with consent only. | The only zero-cost, account-free option for the cells no direct technique reaches, using a published feature within its published limits. Cloudflare TURN or Workers (account, billing, terms), public relays (terms) and Nostr (R0.7) stay rejected. |
| D-60 | While charging, an extra persisted job checks about every 5 minutes (`setRequiresCharging`) | No job quota while charging (AOSP `QuotaController.isQuotaFreeLocked`) and no battery drawn. No account, no new permission. |
| D-61 | Optional UnifiedPush (AND_3) instant wake, off by default, debug only. The wake carries the fixed payload `w` (RFC 8291) and no instruction; a valid-token delivery runs the normal check-in as a visible service or an expedited job. The endpoint is a capability URL kept out of the desktop page, logs and listings. Debug manifest may export exactly the connector receiver (four actions) and the raise service, and query distributors. | Seconds instead of 15 minutes without a Google account or proprietary SDK. Firebase rejected: needs the owner's Google/Firebase account and Play services. Exact alarms and a resident service rejected (permission default, invariant). |
| D-62 | Resilience rules: ignore requests older than the current consent; pre-seal forget notices for 30 daily topics and keep the emergency stop 7 days, reposted every 6 h; refuse preventive copies under 30 % battery when not charging and report Battery Saver; retry ICE signals on HTTP 429 (4 tries, ≤ 10 s each) and ntfy 5xx or network errors (3 tries) | Queued requests must not survive revocation; revocation must outlive the 12-hour cache (closes R7-1); rescue still works on low battery; real ntfy produced 429 and 500 under test. |
| D-63 | Keep the debug package `.r07` and the session debug key; version code 8, 0.8.0-proto | Installs over R0.7 and keeps its pairing and consent, so the owner does not re-pair. A new `.r08` package was rejected because it would force re-pairing. Release manifest unchanged. |
