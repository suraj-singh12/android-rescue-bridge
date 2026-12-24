# 1. Executive summary and recommendation

Part of the [feasibility package](README.md). Labels (CODE, SIM, DOC, INF) are defined in the index.

## Answer

Internet support is **feasible**. The recommended product is not the existing ADB tunnel. It is a new, visible **Rescue Companion** Android app that serves a small, read-mostly file protocol, connected to the Mac workspace through a **blind relay** with **end-to-end mutual TLS 1.3** between the Mac and the phone. Local keeps its identity, Basic and Power modes, review flow, receipts and verification. Local gains one new connection option, **Internet**, behind a transport interface.

The existing Remote prototype should be **replaced at the protocol layer and kept as reference and as a legacy lab tool**. Its operating ideas are worth keeping: outbound-only connections from both sides, self-hosted relay on the Python standard library, visible foreground service with a Stop action, `START_NOT_STICKY`, no boot start, Keystore-encrypted config. Its core design is not: one shared bearer token for both roles, a relay that terminates TLS and reads plaintext ADB, and a dependency on `adb tcpip 5555`. Evidence: [assessment](02-CURRENT_IMPLEMENTATION_ASSESSMENT.md) and experiment [E1](10-EXPERIMENTS.md#e1-existing-relay-properties).

## Why not just tunnel ADB

| Concern | ADB tunnel (today's Remote) | Companion (recommended) |
| --- | --- | --- |
| Setup by the phone owner | USB cable and a computer once for `adb tcpip 5555`. The setting can reset on reboot. (DOC: [Android adb docs](11-SOURCES.md#android-platform), CODE: Remote README) | Install an APK and approve an invite on the phone. |
| Confidentiality against the relay | The relay terminates TLS and handles plaintext ADB. Legacy `adb tcpip` is itself unencrypted (DOC: AOSP). SIM E1 shows a relay operator reading tunnelled bytes. | Relay sees ciphertext only. SIM E2. |
| What a stolen credential gives | Full ADB shell on the phone, if the Mac's ADB key is also trusted. | Only the scoped file protocol the phone allows for the session. |
| Authentication | One token, same for phone and Mac. SIM E1: the Mac-side token can register as the phone. | Separate key per endpoint, pinned both ways. SIM E2. |
| Fit with the owner's rule: no unrestricted internet-facing command execution | Violates it by design. | Satisfies it: there is no shell. |
| Local feature parity | Highest. Shell, scrcpy, install and advanced work unchanged. | Lower. Those features stay Local-only. |
| Physical evidence | None. The APK was never built in the record. | None yet. Needs the [validation plan](09-PHYSICAL_VALIDATION_PLAN.md). |

## Recommended architecture in one picture

```text
Android phone                       Blind relay (you run it)                macOS workspace
Rescue Companion app   TLS 1.3, mutual, pinned keys, end to end            Android Rescue Local
  scoped file service  <============================================>      Internet transport provider
  visible notification        outbound only            outbound only         same review, receipts, verification
  Stop, time limit     ----> rendezvous id, splices bytes <----           no inbound port, no shell
```

Details: [options and decision record](04-ARCHITECTURE_OPTIONS.md), [integration](07-PRODUCT_INTEGRATION.md), [threat model](06-THREAT_MODEL.md).

## What the first release contains

- Include: pairing and revocation, Quick Rescue categories, browse, recover files and folders with SHA-256 verification, receipts, cancel, resume after disconnection.
- Defer to a later release: Share (send files to the phone).
- Exclude from Internet permanently unless the owner decides otherwise: Phone Shell, Mac ADB tab, scrcpy screen control, silent or remote APK install, `run-as` private app data, provider data (SMS, call log, contacts), bug reports. Details: [capability matrix](03-CAPABILITY_MATRIX.md).

## Expected cost (no purchases were made; figures read 2026-12-23)

| Item | Cost | Source and caveat |
| --- | --- | --- |
| Relay on a small EU VPS | about EUR 6 per month excluding VAT, 20 TB traffic included | Hetzner page listed the CX23 at EUR 5.99 but marked it "not available" when read. Prices rose twice in 2026. Treat as a range of EUR 6 to 17. |
| Relay on Oracle Always Free | EUR 0, 10 TB outbound per month | Oracle can reclaim idle compute and needs a card to sign up. The official page could not be fetched; the figure comes from secondary sources. Verify before relying. |
| Relay on Cloudflare Durable Objects free plan | EUR 0, but no bandwidth figure is published and large-transfer terms for this use are unconfirmed | Not recommended for the first release. See [connectivity](05-CONNECTIVITY_AND_COST.md). |
| Not suitable | ngrok free: 1 GB of data per month. | DOC: ngrok free-plan limits. |
| Android build and signing | EUR 0 (own signing key, sideload) | Google Play is not pursued. See decision O2. |
| Independent security review before release | not estimated | Recommended. Owner decision O11. |

Relay bandwidth equals the data you recover. One TB recovered per month is about 1 TB of relay traffic, far below 10 to 20 TB. The phone's upload speed is the real limit: 10 GB at 20 Mbit/s takes about 67 minutes ([table](05-CONNECTIVITY_AND_COST.md#2-transfer-time-by-uplink-speed)).

## Principal risks

1. **Android background behavior on real phones is unproven.** Doze, OEM task killers and network handoffs can stop the service. No physical test exists. Mitigation: [validation plan](09-PHYSICAL_VALIDATION_PLAN.md) before M5.
2. **Storage coverage is narrower than ADB.** A normal app cannot read `Android/data`, and broad access needs the user-granted All files access permission. Local's incomplete-coverage acknowledgement must carry over. (DOC: Android storage pages.)
3. **Device identity differs.** Local binds work to the hardware serial, build fingerprint and model. A normal app cannot read the hardware serial (DOC: `Build.getSerial`). Internet needs its own identity class or a one-time ADB-verified link. Decision O7.
4. **Local's own documents say it is "not a remote access service or relay".** Adding an outbound transport needs an explicit owner amendment. Decision O1.
5. **Sideloaded APK trust.** A non-technical phone owner must allow installs from unknown sources. Supply-chain and social-engineering risk is real. See [threats T11, T14](06-THREAT_MODEL.md).
6. **Cryptographic design needs expert review.** The pairing handshake here is a design, with a simulated check only.

## Owner decisions that materially change the design

Full list with recommendations is in the [handoff](12-HANDOFF.md#open-decisions). The ones that move architecture or cost:

| ID | Decision | Recommendation |
| --- | --- | --- |
| O1 | Allow Local to gain an outbound-only Internet transport and amend its "not a relay" wording | Yes, relay server stays in Remote |
| O2 | Broad All files access, or narrower pickers only | All files access, with scope enforced inside the app |
| O4 | Who runs the relay and where | Owner-run small VPS, with Oracle free tier as a trial. **Superseded in R0.1** by [O4 revised](r0.1/04-DECISION_RECORDS.md#o4-revised-relay-provision-at-zero-cost) |
| O5 | First release read-only, or read and Share | Read-only first |
| O6 | Ever offer ADB over the Internet | No for R1. Revisit after R7 |
| O7 | Link Internet phones to USB identities | One-time optional link, otherwise a separate identity class |

## What was and was not verified

- Ran (SIM): three loopback experiments, 8 + 8 + 7 checks, synthetic data, mock devices. See [experiments](10-EXPERIMENTS.md).
- Not run: any Android build, emulator or physical device; any real network; any provider account. Every Android behavior claim in this package is DOC or INF until the [physical plan](09-PHYSICAL_VALIDATION_PLAN.md) runs.
