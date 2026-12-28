# Android Rescue Bridge project state

## 28 December 2026 · Companion R0.8

Implementation `6b876ed8`, `98946a87` and review fixes `e30c8b2f` on `feature/r08-internet-reliability`, stacked on [draft PR #86](https://github.com/suraj-singh12/android-rescue-bridge/pull/86) at `6d429ebd`, which is stacked on #85 and #84. Target `experimental/rescue-remote`. Draft PR: [#87](https://github.com/suraj-singh12/android-rescue-bridge/pull/87). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Diagnosed the R0.7 failures from ICE statistics (destination-dependent IPv4 mappings; no UDP). Added dual-stack ICE with IPv6 ranking, Mac-only router port mapping (PCP, NAT-PMP, UPnP) with ICE-TCP, and an opt-in encrypted small-file fallback through ntfy attachments that needs the phone owner's consent. Faster availability: about 5-minute checks while charging and optional UnifiedPush instant wake through the free ntfy app (Firebase rejected: account). Resilience: stale requests ignored after re-consent, forget and stop notices outlive the cache (R7-1), low-battery rule, 429 and 5xx retries. Upgrades R0.7 in place (same package and key). ₹0. Simulation only: exact R0.7 cells 4/8 IPv4-only (unchanged), 7/8 with IPv6, symmetric phones connect with Mac port mapping, UDP-blocked phone over TCP on loopback, fallback recovers small files in 4/4 failing cells and through the real ntfy server. Resilience 7/7. Go 77 pass, race clean, 68 Android checks, lint 0, both policies, kit rehearsal 9/9. No emulator, phone, Mac, router, IPv6 or independent-internet result.

[Evidence](../android-rescue-remote/companion-r03/preserved-evidence-r08/README.md) · [Qualification](../android-rescue-remote/companion-r03/preserved-evidence-r08/QUALIFICATION.md) · [Connectivity](../android-rescue-remote/companion-r03/preserved-evidence-r08/CONNECTIVITY.md) · [Security](../android-rescue-remote/companion-r03/preserved-evidence-r08/SECURITY.md) · [Owner guide](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R08.md)

**Next gate · owner.** From the delivered kit run `bash accept-r08.sh smoke`, then `independent` in both directions, `wake`, `reboot`, `unavailable` and one `extended` run; `fallback` only where `independent` failed. Accept when: no phone touch after consent, notification with Stop seen, Stop ends the copy, restart plus one unlock resumes, instant wake starts a copy within about a minute, and each network outcome is recorded. **Engineering:** R8-1 field measurements of carriers and routers; R8-2 NAT64; R8-3 second mailbox operator. G2–G4 stay closed.

## 27 December 2026 · Companion R0.7

Implementation `40595158` on `feature/r07-persistent-recovery`, stacked on [draft PR #85](https://github.com/suraj-singh12/android-rescue-bridge/pull/85) at `45e015c9`, which is stacked on [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84). Target `experimental/rescue-remote`. Draft PR: [#86](https://github.com/suraj-singh12/android-rescue-bridge/pull/86). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Added opt-in ongoing personal recovery behind explicit consent: a persisted JobScheduler check-in (about every 15 minutes, restored after reboot and first unlock), a sealed public mailbox on the ntfy protocol for availability, requests and ICE signalling, visible serving with Stop, pause, turn off, emergency stop code, 90-day consent, and a loopback Mac app with Quick Rescue, browse, progress, retry and incremental preventive copies. ₹0, no account. Go suite, race, 64 Android checks, lint, both manifest policies and 180 renders pass. Virtual NAT 4/8 direct (symmetric and UDP-blocked phones fail; no internet fallback). Resilience 7/7. 3/3 full recoveries through the real ntfy v2.39.0 server on loopback. Kit command lines 7/7 against a simulated phone. No emulator, phone, Mac or independent-internet result.

[Evidence](../android-rescue-remote/companion-r03/preserved-evidence-r07/README.md) · [Qualification](../android-rescue-remote/companion-r03/preserved-evidence-r07/QUALIFICATION.md) · [Connectivity](../android-rescue-remote/companion-r03/preserved-evidence-r07/CONNECTIVITY.md) · [Security](../android-rescue-remote/companion-r03/preserved-evidence-r07/SECURITY.md) · [Owner guide](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R07.md)

**Next gate · owner.** From the delivered kit run `bash accept-r07.sh smoke`, then `reboot`, `unavailable`, `independent` and one `extended` run on the Apple Silicon Mac and test phone. Accept when: no phone touch after consent, notification with Stop seen, Stop ends the copy, restart plus one unlock resumes, and independent-network outcomes are recorded both ways. **Engineering:** R7-1 repost forget and stop notices beyond the 12-hour cache; R7-3 port mapping. G2–G4 stay closed.

## 27 December 2026 · Companion R0.6

[Draft PR #85](https://github.com/suraj-singh12/android-rescue-bridge/pull/85) · [Preserved snapshot](https://github.com/suraj-singh12/android-rescue-bridge/tree/b8dde751fe4af08ff1c1d6a6cb23b74a8f38585e/android-rescue-remote/companion-r03/preserved-evidence-r06)

Implementation `f791e82a`, supplemental tests `364fb74c` on `feature/r06-recovery`, stacked on [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84) at `6b3478f3`. Target `experimental/rescue-remote` (`2bb79e04`). No merge, deployment or release. Local and the separate ADB bridge remain unchanged.

Host-qualified debug prototype. A private exchange can establish direct access when networks permit. Trusted access requires an owner-started 30-minute window and reachable saved private address. No always-on mode or public relay. No R0.6 hardware or internet certification. The R0.5 observations below are superseded by the linked owner report.

[Evidence](../android-rescue-remote/companion-r03/preserved-evidence-r06/README.md) · [Qualification](../android-rescue-remote/companion-r03/preserved-evidence-r06/QUALIFICATION.md) · [Personal access review](../android-rescue-remote/companion-r03/preserved-evidence-r06/SECURITY.md) · [Owner instructions](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE.md) · [R0.5 hardware account](../android-rescue-remote/companion-r03/preserved-evidence-r06/R05-PHYSICAL.md)

**Next gate · owner and engineering.** Run A7, A6 and A5 on the Apple Silicon Mac and Samsung with --resume. Require verified forced-relay bytes, Stop during transfer, locked-screen recovery and a positive verified Wi-Fi resume offset. Then check code comparison, pairing, locked read and removal on both ends. Obtain an independent-network direct receipt separately. Preserve reviewed, sanitised evidence in a new linked run. G2–G4 remain closed to deployment.

## 26 December 2026 · Companion R0.5 review

[Live tracker](programme/PROGRAMME_TRACKER.md) · [Evidence](../android-rescue-remote/companion-r03/preserved-evidence-r05/README.md) · [Handoff](HANDOFF.md)

At preservation, [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84) was open from `redesign/r0.5-companion` into `experimental/rescue-remote` at `2bb79e04`. Its implementation snapshot is `7f04cad9`. GitHub reported no checks on that head. Host results are recorded separately. Stable main was `c0a78adb` and dev was `5a080d72`. No branch promotion, Local change, release, deployment or installation was performed.

The debug and test-key release variants built, 49 Android tests passed per variant, debug lint and both manifest policies passed, and Go vet and tests passed. The [qualification record](../android-rescue-remote/companion-r03/preserved-evidence-r05/QUALIFICATION.md) retains initial relay failures and smaller retries. The 95 Android renders cover synthetic states. No emulator or physical evidence was collected. Earlier Remote validation below concerns a separate prototype.

The owner reviews the [gallery](../android-rescue-remote/companion-r03/preserved-evidence-r05/gallery/README.md) and completes G1 on a test phone and Apple-silicon Mac. The relay maintainer should investigate concurrent test variance. G2–G4 remain open and deployment stays disabled. [Issue #81](https://github.com/suraj-singh12/android-rescue-bridge/issues/81) tracks continuity. The standing orders here apply to this branch and have not been promoted by this work.

## 24 December 2026 · stable documentation baseline

Reviewed [main at 29bd1317](https://github.com/suraj-singh12/android-rescue-bridge/commit/29bd1317b9a107ff6219c7e7f91f37bc4a4d6847) against the committed implementation. [Local v3.1.0](https://github.com/suraj-singh12/android-rescue-bridge/releases/tag/v3.1.0) was published on 22 December from `ab2d211d83bd16ff42b8bf75740f4a88081a21b8`. The subsequent stable README and illustrations describe that build. See the [candidate record](https://github.com/suraj-singh12/android-rescue-bridge/issues/71#issuecomment-7941855433) for the extent of qualification. The CLI engine still identifies as 2.1.1. Neither an installation on a particular Mac nor device compatibility follows from publication.

The separate Remote prototype has [historical simulated checks](../android-rescue-remote/VALIDATION.md). That record leaves Android build and physical acceptance open. No combined Local and Remote device qualification is claimed. This documentation review adds no new device evidence.

[Handoff](HANDOFF.md) · [Operating procedure](SOP.md) · [Owner guides](../user-docs/README.md)
