# Remaining physical-device and deployment validation

Nothing below has been executed. Every item needs owner-provided devices, networks or accounts, which this phase excluded. Results must be recorded as physical evidence, kept separate from the R0.2 simulation evidence.

## Prerequisites (owner decisions)

| Gate | Action | Owner input |
|---|---|---|
| G2 | Confirm Cloudflare terms permit the scoped encrypted relay (proxy and large-file clauses) | Legal review or written Cloudflare confirmation |
| G3 | Create a free Cloudflare account. Confirm no payment method is requested. Deploy `relay-worker` with `TEST_MODE=0`. | Account owner |
| — | Provide at least 3 Android phones and 2 desktops | Hardware |
| — | Build an Android harness app that embeds the Go core (gomobile or c-shared + JNI), with SAF folder picker, foreground service (visible notification with Stop), approval screen with SAS | Development |

## Phase P1 — relay on the real platform (G4)

1. Deploy to `*.workers.dev`. Run `arr-phone` and `arr-desktop` from two desktops on different ISPs, relay only (`--p2p=false`).
2. **Measure:**
   - connect time;
   - throughput at 256 KiB and 1 MiB messages and at 1 and 4 MiB windows;
   - DO memory errors (1102 / exceeded memory);
   - request and duration counters in the dashboard per GiB.
   - Compare with the arithmetic in CLOUDFLARE_RELAY.md.
3. Exhaust the free requests deliberately on a test account, or a dedicated worker with a low synthetic limit if available. Record the exact HTTP status, body and close codes. Record whether open sockets are terminated, and when the limits reset.
4. **Pass:**
   - 1 GiB relayed with SHA-256 verified;
   - no memory resets;
   - billing counters consistent with the arithmetic within 2×;
   - the exhaustion error is classified by the client.

## Phase P2 — device matrix

| Axis | Values |
|---|---|
| Android | 10, 12, 13, 14, 15, 16 (and 17 preview if available, for local-network permission) |
| OEMs | Pixel, Samsung, Xiaomi/Redmi, one low-RAM device |
| Networks (phone) | Home Wi-Fi; two or three mobile carriers (record CGNAT type with a STUN mapping test, IPv6 availability); public or hotel Wi-Fi; a UDP-blocking corporate Wi-Fi if available |
| Networks (desktop) | Home broadband; office network; mobile hotspot |

For each phone network × desktop network pair, run 5 sessions and record:
- path chosen and its success;
- connect time;
- RTT;
- 1 GiB throughput (direct and relay forced);
- phone CPU and battery drain per GiB;
- temperature;
- thermal throttling.

Repeat with IPv6 candidates enabled (D-20).

## Phase P3 — Android runtime behaviour

- Screen off, Doze and app standby during transfer, with the foreground service running and with it stopped. Record whether the service keeps network access.
- Wi-Fi ↔ mobile handover mid-transfer, with and without a ConnectivityManager-triggered reconnect (D-21). Target: resume ≤ 3 s after the new network is available.
- Battery saver, data saver, background restrictions.
- Android 15+ `dataSync` 6-hour limit versus `connectedDevice` or `specialUse` foreground-service types.
- Process death (swipe away) mid-transfer: the session must end and not restart silently. Check that no boot receiver exists.
- Check that the SAF scope offers exactly the approved trees, with no access outside them.

## Phase P4 — security and UX on hardware

- **SAS comparison by voice:** measure error rate with 5 non-technical owners. Approval must be impossible without displaying the code.
- **Revocation:** time from Stop in the notification to desktop refusal, on direct and relayed paths. Target ≤ 1 s.
- **Invite handling:** sharing via messaging apps, expiry, a second desktop refused, 5 bad secrets end the session.
- **Packet capture** on the phone's Wi-Fi: only DTLS, TLS and WSS ciphertext. No file names or content visible.

## Phase P5 — goodput-aware path policy (D-22)

From P2 data, compare direct and relayed goodput on lossy mobile links. Decide whether to prefer the relay for bulk transfer when the direct goodput is below a threshold, within the daily quota budget.

## Exit criteria for the next gate

- **Success rates:** ≥ 95% session success across the P2 matrix with the relay enabled. Direct success rate measured and reported per pair class.
- **Integrity:** zero integrity failures, zero overwrites, zero accesses outside scope.
- **Revocation and resume:** revocation ≤ 1 s; resume after handover ≤ 3 s with D-21.
- **Relay costs:** measured cost per GiB within the free quota for the intended usage, with G2 and G3 closed.
