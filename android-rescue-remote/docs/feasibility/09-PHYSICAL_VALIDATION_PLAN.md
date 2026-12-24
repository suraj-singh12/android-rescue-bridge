# 9. Physical validation plan

Part of the [feasibility package](README.md). **Every test here is pending.** No physical phone, emulator or real network was used for this package, and the Android prototype in Remote has never been built in the record. Results of simulated experiments ([E1 to E3](10-EXPERIMENTS.md)) must not be cited as results of these tests.

Run these in milestone M3 (smoke) and M5 (full). Use synthetic or the owner's own disposable data only. Never commit device data, logs with real paths, keys, invites or tokens.

## Test bed

| Item | Requirement |
| --- | --- |
| Phones | At least four physical phones, owned by the owner or lent for the test: (1) a Pixel on current stock Android; (2) a Samsung phone with One UI; (3) a Xiaomi, Oppo or similar phone whose vendor skin kills background apps aggressively; (4) a phone on Android 10 or 11 (the minimum API 29 candidate). Add a low-memory phone if available. An emulator is allowed for functional rows only and is labelled as emulator evidence. |
| Android versions | Record API level and security patch for each. Cover 10 or 11, 13, 14 and the newest available. |
| Mac | The owner's Mac running the Local build under test. Record macOS version and Python version. |
| Relay | A small VPS the owner controls, in one region near and one far from the Mac. Record RTT with `ping`. Never a public relay for other users. |
| Networks | Home Wi-Fi on a normal router; the phone on mobile data (carrier and generation recorded; ask the carrier or check the phone's public address against its local address to see whether CGNAT applies); a network that allows only outbound 80 and 443; an IPv6-only or NAT64 network if one exists; a captive-portal Wi-Fi if one exists. |
| Baseline tools | A plain TCP throughput check between the same endpoints (any standard tool) so results can be stated as a fraction of the path capacity. |
| Record for every run | Date, commit, build id, phone model and API, network, relay region, RTT, test id, result, raw numbers, whether a human watched the phone screen. |

## Networks

| ID | Test | Steps | Measure | Pass |
| --- | --- | --- | --- | --- |
| P-N1 | Baseline, Wi-Fi phone | Pair, start a session, recover 1 GB of synthetic files | Connect time, throughput versus baseline | Targets in [roadmap](08-ROADMAP.md#provisional-performance-targets) |
| P-N2 | Mobile data behind carrier NAT | Same, phone on mobile data only | Same, plus whether the connection stays up for 30 min idle with keepalive | Works. Keepalive interval chosen from data. |
| P-N3 | **Wi-Fi to mobile and back during a transfer** | Start a 1 GB recovery. Turn Wi-Fi off, then on. Toggle airplane mode for 20 s. | Time to reconnect, bytes re-sent, final hash | Recovers without user action on the Mac, re-sends at most two chunks, hash matches. Record how long a dead TCP stays undetected. |
| P-N4 | **Firewall allowing only 443** | Mac or phone on a 443-only network | Does the session establish on 443? | Works on 443. If not, record what blocks it. |
| P-N5 | IPv6-only or NAT64 | If available | Connect | Works or documented |
| P-N6 | Captive portal Wi-Fi | Connect before and after login | Failure message and recovery | Clear message, no crash |
| P-N7 | Phone with a VPN active | Start a session with another VPN on | Works or fails clearly | Documented behavior |
| P-N8 | Poor link | Use a network conditioner on the Mac or a weak signal | Throughput, retries, resume | No corruption. Progress remains honest. |

## Background and battery

| ID | Test | Steps | Measure | Pass |
| --- | --- | --- | --- | --- |
| P-B1 | **Screen off on battery, 2 hours** | Start a session. Screen off. Do not touch the phone. Mac pulls a file every 10 min | Did every pull succeed, battery drop per hour, keepalive cost | All pulls succeed or the failure mode is recorded. Number published. |
| P-B2 | Battery saver on | Repeat with saver | Same | Documented |
| P-B3 | **Vendor task killer** | On the vendor-skin phone, leave the app in the background 30 min with default battery settings | Was it killed? What setting prevents it? | Documented. Any needed setting is shown in the app as an honest optional hint. |
| P-B4 | **Task Manager stop** | From the notification drawer, stop the app during a transfer | Mac state, phone state | Session ends cleanly. Mac shows "stopped by the phone". No restart. |
| P-B5 | Reboot | Reboot during a session | Does anything start by itself? | **Nothing starts.** (matches `START_NOT_STICKY` and no boot receiver) |
| P-B6 | Force stop and swipe away | Both | Same | Ends. No resurrection. |
| P-B7 | Doze | Leave an idle phone on battery overnight with the session still enabled but the time limit disabled in a debug build | Does the service survive? Is the connection alive? | Documented. The time limit makes this a diagnostic, not a requirement. |

## Storage and permissions

| ID | Test | Steps | Measure | Pass |
| --- | --- | --- | --- | --- |
| P-S1 | **Scope enforcement** | Grant only Photos for the session. From a test client, request a document path, a path with `..`, a symlink and a path in another app's `Android/data` | Responses | Every out-of-scope request is refused by the phone, not by the Mac |
| P-S2 | **Coverage versus ADB** | On each phone, run Local's Quick Rescue over USB and over Internet on the same synthetic files plus the phone's real folder layout (the owner's own data, counts only) | Count and size per category from each path; list of what Internet cannot see | Differences understood and documented for the coverage banner |
| P-S3 | Selected photos mode (Android 14 and later) | Grant Selected photos only | Does the app say coverage is partial? | Yes |
| P-S4 | APK visibility | Read `sourceDir` and split paths of a non-system app | Which apps are readable, with and without `QUERY_ALL_PACKAGES` | Documented for C9 |
| P-S5 | All files access flow | Grant and revoke the permission on each vendor skin | Steps and failure modes | Instructions for each vendor tested |
| P-S6 | Secondary volumes and users | SD card, work profile, secondary user if available | Visibility | Documented |

## Transfers

| ID | Test | Steps | Measure | Pass |
| --- | --- | --- | --- | --- |
| P-T1 | 1 GB single file | Recover and verify | Time, hash | Matches. Throughput versus baseline recorded. |
| P-T2 | 10 GB across several files | As above. Run only with owner approval for disk and data use. | Time, memory on both ends | Completes or resumes across two sessions with matching hashes |
| P-T3 | 50,000 small files | Quick Rescue and copy | Listing time, catalog memory on the Mac, phone CPU and battery | No stall. Compare to Local's simulated numbers without claiming equivalence. |
| P-T4 | Random interruption | Kill the connection at random offsets (conditioner, airplane mode) 20 times | Hash of every result, re-sent bytes | All match |
| P-T5 | Source changes | Edit or replace a file on the phone between sessions | Local marks it changed | Never spliced |
| P-T6 | Name edge cases | Unicode, long names, trailing spaces, control characters, case-colliding names | Names preserved byte for byte on the Mac | Matches Local's existing guarantees |

## Lifecycle and security

| ID | Test | Steps | Pass |
| --- | --- | --- | --- |
| P-L1 | Pairing | Pair with words and approval | Completes only when both humans approve |
| P-L2 | Wrong words | Operator confirms but words differ on the phone, and the phone refuses | No pairing |
| P-L3 | Revoke on the phone | During a transfer, press Forget | Mac session ends under the target. Pin removed. |
| P-L4 | Revoke on the Mac | During a transfer, Forget | Phone session ends and shows why |
| P-L5 | Time and idle limits | Let each expire. Change the phone's wall clock. | Ends on the monotonic clock |
| P-L6 | Invite reuse and expiry | Use an invite twice, then after expiry | Refused |
| P-L7 | Relay restart mid-session | Restart the relay | Both sides reconnect or stop clearly, no corrupt file |
| P-L8 | Relay unreachable at start | Block the relay | Clear message on both sides |
| P-L9 | Look-alike APK | Install an APK signed with a different key | The signing fingerprint in the app does not match the operator's message |

## Identity

| ID | Test | Pass |
| --- | --- | --- |
| P-I1 | Reinstall the app | New key, treated as a different device, old pin refused |
| P-I2 | Factory reset | Same |
| P-I3 | Two phones of one model | Distinguished by key and the owner's name |
| P-I4 | Optional serial link (if O7 accepts it) | Link made over USB, then Internet case resumes against the same case; unlinked case refused |

## Reporting

Write each result in a dated file under the Remote docs area, with the label **PHYS** only for the devices and networks actually used. Do not generalize to other models. Failed and skipped rows stay in the table.

## R0.1 additions (P-C group)

From the [R0.1 addendum](r0.1/README.md). Any R0 row that tests a hosted VPS relay is superseded by these. Use synthetic data only. Record network type, NAT type from STUN, candidate type that carried the data.

| ID | Test | Steps | Measure | Pass |
| --- | --- | --- | --- | --- |
| P-C1 | Direct, same Wi-Fi | Phone and Mac on one LAN, WebRTC channel | Open rate over 10 tries, candidate type, speed | Opens; byte-exact |
| P-C2 | Direct, phone on mobile data, Mac on home network | Public STUN only | Open rate over 10 tries per carrier | Rate recorded; no claim below that |
| P-C3 | IPv6 | Phone and Mac both with global IPv6 | Does a host IPv6 candidate connect? | Documented |
| P-C4 | Hard NAT or CGNAT carrier | Repeat P-C2 on a CGNAT carrier | Open rate; time to fail | Failure is clean "no path" |
| P-C5 | Pinned fingerprint on Android | Swapped fingerprint, revoked phone | Refusal before data | Refused |
| P-C6 | Gate G3 relay | Free Worker relay, 2 hour session | CPU limit hits, quota behaviour, resume | Documented; no card prompt |
| P-C7 | Resume across transports | Break a direct session, resume on relay or direct | Duplicate bytes | Under two chunks |
