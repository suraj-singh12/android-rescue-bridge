# Android Rescue Bridge handoff

## Resume R0.9 · 28 December 2026

Implementation `e74b549c` on `feature/r09-recovery-engines`, stacked on [draft PR #87](https://github.com/suraj-singh12/android-rescue-bridge/pull/87) at `df84794f`, which is stacked on #86, #85 and #84. Target `experimental/rescue-remote`. Draft PR: [#88](https://github.com/suraj-singh12/android-rescue-bridge/pull/88). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Before editing, compare GitHub refs and the [increment since #87](https://github.com/suraj-singh12/android-rescue-bridge/compare/df84794fb6e7c916c88fa70040898581e283ca22...feature/r09-recovery-engines). Read D-64–D-72, the R0.9 security review and the engine comparison. Saved copies live on the Mac: never delete or replace job copies, never let a phone change remove an earlier saved copy, never store or log the recovery code, never upload anywhere the owner did not type, never auto-accept Syncthing folders. The R0.9 Mac kit stays compatible with R0.8 phones (optional `done` body). Run the `TestR09*`, `internal/vault`, `internal/saved` and `internal/stsync` tests with the real programs and `acceptance/r09/rehearse-host-r09.sh` after changing saved copies, restores or Syncthing; the R0.8 rules still apply to the mailbox and transport. Rebuild private deliveries with `acceptance/r09/package-r09.sh` ([provenance](../android-rescue-remote/companion-r03/preserved-evidence-r09/PROVENANCE.md)). Ask the owner for the privately delivered R0.9 debug keystore before building R0.10, so it can update R0.9 in place.

[Evidence](../android-rescue-remote/companion-r03/preserved-evidence-r09/README.md) · [Engines](../android-rescue-remote/companion-r03/preserved-evidence-r09/ENGINES.md) · [Qualification](../android-rescue-remote/companion-r03/preserved-evidence-r09/QUALIFICATION.md) · [Security](../android-rescue-remote/companion-r03/preserved-evidence-r09/SECURITY.md) · [Owner guide](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R09.md)

**Next gate · owner.** From the delivered kit run `bash accept-r09.sh smoke` (about 10 minutes), then `saved`; optionally `offmac`, `providers` and `syncthing`, and the open R0.8 phases. Accept when: the real phone's automatic copy becomes a verified saved copy, every synthetic file is recovered with the phone switched off, the recovery code alone restores them, and the page labels saved copies as not current. **Engineering:** R9-1 field results for Syncthing-Fork and one owner storage; R9-2 dependency licence texts before wider distribution; R9-3 a Mac schedule without the open page; R8-1–R8-4 carry forward. G2–G4 stay closed.

## Resume R0.8 · 28 December 2026

Implementation `6b876ed8`, `98946a87` and review fixes `e30c8b2f` on `feature/r08-internet-reliability`, stacked on [draft PR #86](https://github.com/suraj-singh12/android-rescue-bridge/pull/86) at `6d429ebd`, which is stacked on #85 and #84. Target `experimental/rescue-remote`. Draft PR: [#87](https://github.com/suraj-singh12/android-rescue-bridge/pull/87). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Before editing, compare GitHub refs and the [increment since #86](https://github.com/suraj-singh12/android-rescue-bridge/compare/6d429ebdbf982b84af80dede2e25a3099ebf48be...feature/r08-internet-reliability). Read D-56–D-63 and the R0.8 security review. The mailbox carries file data only for the consented small-file fallback, encrypted and budgeted. A wake carries no instruction. Port mapping is Mac-only and per window. The debug package stays `.r07` so it upgrades R0.7 in place. Rebuild private deliveries with `acceptance/r08/package-r08.sh` ([provenance](../android-rescue-remote/companion-r03/preserved-evidence-r08/PROVENANCE.md)). Run `TestR07*`, `TestR08*` and `acceptance/r08/rehearse-host-r08.sh` against a local ntfy server with attachment limits after changing the mailbox, check-in, runner, candidates, wake or fallback. Space real-ntfy groups apart (shared 60-request burst).

[Evidence](../android-rescue-remote/companion-r03/preserved-evidence-r08/README.md) · [Qualification](../android-rescue-remote/companion-r03/preserved-evidence-r08/QUALIFICATION.md) · [Connectivity](../android-rescue-remote/companion-r03/preserved-evidence-r08/CONNECTIVITY.md) · [Security](../android-rescue-remote/companion-r03/preserved-evidence-r08/SECURITY.md) · [Owner guide](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R08.md)

**Next gate · owner.** From the delivered kit run `bash accept-r08.sh smoke`, then `independent` in both directions, `wake`, `reboot`, `unavailable` and one `extended` run; `fallback` only where `independent` failed. Accept when: no phone touch after consent, notification with Stop seen, Stop ends the copy, restart plus one unlock resumes, instant wake starts a copy within about a minute, and each network outcome is recorded. **Engineering:** R8-1 field measurements of carriers and routers; R8-2 NAT64; R8-3 second mailbox operator. G2–G4 stay closed.

## Resume R0.7 · 27 December 2026

Implementation `40595158` on `feature/r07-persistent-recovery`, stacked on [draft PR #85](https://github.com/suraj-singh12/android-rescue-bridge/pull/85) at `45e015c9`, which is stacked on [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84). Target `experimental/rescue-remote`. Draft PR: [#86](https://github.com/suraj-singh12/android-rescue-bridge/pull/86). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Before editing, compare GitHub refs and the [increment since #85](https://github.com/suraj-singh12/android-rescue-bridge/compare/45e015c988ef91fd13e6f148eda63a7792f53282...feature/r07-persistent-recovery). Read D-47–D-55 and the R0.7 security review. The mailbox carries sealed signalling only. Never serve without the Stop notification, beyond authorised ∩ granted ∩ requested folders, or with approval prompts. Rebuild private deliveries with `acceptance/r07/package-r07.sh` ([provenance](../android-rescue-remote/companion-r03/preserved-evidence-r07/PROVENANCE.md)). Run `TestR07*` and `acceptance/r07/rehearse-host-r07.sh` against a local ntfy server after changing the mailbox, check-in or runner.

[Evidence](../android-rescue-remote/companion-r03/preserved-evidence-r07/README.md) · [Qualification](../android-rescue-remote/companion-r03/preserved-evidence-r07/QUALIFICATION.md) · [Connectivity](../android-rescue-remote/companion-r03/preserved-evidence-r07/CONNECTIVITY.md) · [Security](../android-rescue-remote/companion-r03/preserved-evidence-r07/SECURITY.md) · [Owner guide](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R07.md)

**Next gate · owner.** From the delivered kit run `bash accept-r07.sh smoke`, then `reboot`, `unavailable`, `independent` and one `extended` run on the Apple Silicon Mac and test phone. Accept when: no phone touch after consent, notification with Stop seen, Stop ends the copy, restart plus one unlock resumes, and independent-network outcomes are recorded both ways. **Engineering:** R7-1 repost forget and stop notices beyond the 12-hour cache; R7-3 port mapping. G2–G4 stay closed.

## Resume R0.6 · 27 December 2026

[Programme tracker](programme/PROGRAMME_TRACKER.md) · [State](PROJECT_STATE.md) · [Build record](../android-rescue-remote/companion-r03/preserved-evidence-r06/PROVENANCE.md)

[Draft PR #85](https://github.com/suraj-singh12/android-rescue-bridge/pull/85) · [Preserved snapshot](https://github.com/suraj-singh12/android-rescue-bridge/tree/b8dde751fe4af08ff1c1d6a6cb23b74a8f38585e/android-rescue-remote/companion-r03/preserved-evidence-r06)

Implementation `f791e82a`, supplemental tests `364fb74c` on `feature/r06-recovery`, stacked on [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84) at `6b3478f3`. Target `experimental/rescue-remote` (`2bb79e04`). No merge, deployment or release. Local and the separate ADB bridge remain unchanged.

Before editing, compare GitHub refs and the [increment since #84](https://github.com/suraj-singh12/android-rescue-bridge/compare/6b3478f310e7572532c9f504c43b16ad503995fb...feature/r06-recovery). Read D-42–46, the evidence and security review. Follow acceptance/package.sh to rebuild private deliveries. Keep Node on the selected private address and workerd on loopback. Never extend the general watchdog for human approval. Resume certifies the specific kit and test phone only. Preserve earlier results.

[Evidence](../android-rescue-remote/companion-r03/preserved-evidence-r06/README.md) · [Qualification](../android-rescue-remote/companion-r03/preserved-evidence-r06/QUALIFICATION.md) · [Personal access review](../android-rescue-remote/companion-r03/preserved-evidence-r06/SECURITY.md) · [Owner instructions](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE.md) · [R0.5 hardware account](../android-rescue-remote/companion-r03/preserved-evidence-r06/R05-PHYSICAL.md)

**Next gate · owner and engineering.** Run A7, A6 and A5 on the Apple Silicon Mac and Samsung with --resume. Require verified forced-relay bytes, Stop during transfer, locked-screen recovery and a positive verified Wi-Fi resume offset. Then check code comparison, pairing, locked read and removal on both ends. Obtain an independent-network direct receipt separately. Preserve reviewed, sanitised evidence in a new linked run. G2–G4 remain closed to deployment.

Missing corrected R0.5 kit, patch and original physical archive must be compared and sanitised if later supplied. Host reproduction does not close a device failure. Escalate any silent access, grant widening, approval mismatch or Stop failure before testing beyond fixtures.

[Owner guides](../user-docs/README.md) · [Instructions](../AGENTS.md) · [Operating procedure](SOP.md) · [Project state](PROJECT_STATE.md)

## Resume R0.5 · 26 December 2026

Start with the [live tracker](programme/PROGRAMME_TRACKER.md), [current state](PROJECT_STATE.md) and [evidence index](../android-rescue-remote/companion-r03/preserved-evidence-r05/README.md). Check [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84) against `experimental/rescue-remote`. The implementation is `7f04cad9`. The preservation update adds documentation and evidence only.

1. **Agent** — Fetch the review branch, then from `android-rescue-remote/companion-r03/preserved-evidence-r05/` run `shasum -a 256 -c SHA256SUMS`. Check the [qualification results](../android-rescue-remote/companion-r03/preserved-evidence-r05/QUALIFICATION.md) before repeating any tests. Preserve the original failures and all earlier snapshots.
2. **Owner** — Review [19 states in five configurations](../android-rescue-remote/companion-r03/preserved-evidence-r05/gallery/README.md). Record approval or specific issues by state and configuration. Verify the separately supplied private kit against [provenance](../android-rescue-remote/companion-r03/preserved-evidence-r05/PROVENANCE.md). If unavailable, record the dependency. A rebuild needs a new digest and a distinct acceptance record.
3. **Owner** — Follow the [Mac guide](../android-rescue-remote/companion-r03/preserved-evidence-r05/PHYSICAL_ACCEPTANCE.md) with synthetic files. G1 remains open until all applicable LAN checks pass with recorded physical evidence. Record failures, skipped steps and follow-up separately. Keep new evidence in a dated directory linked from the tracker.
4. **Relay maintainer** — Investigate timing and worker isolation before relying on concurrent tests. Record a full passing run or reproducible failures. Leave deployment disabled and respect the [remaining gates](../android-rescue-remote/companion-r03/docs/ROADMAP.md).

## Choose the affected path

- **Local** · Start with the [component index](../android-rescue-local/docs/README.md) and [architecture](../android-rescue-local/ARCHITECTURE.md). From `android-rescue-local/`, trace the launcher to `rescue_app/webapp.py`, bundled `ui/` inside that package, then connection and operation managers. Check the phone generation and reviewed scope before following any worker.
- **Transfers** · Follow `transfer_api.py` to `transfers.py` and `transfer_worker.py`. Preserve [receipt validation and retry](../android-rescue-local/docs/TRANSFER_INTEGRITY.md). Keep [outbound](../android-rescue-local/docs/OUTBOUND.md) review and destination checks separate. The compatibility CLI and older cases depend on `android_rescue.py`.
- **Remote** · Read the [prototype architecture](../android-rescue-remote/ARCHITECTURE.md) and [validation limits](../android-rescue-remote/VALIDATION.md). Keep the Android agent, relay and Mac client outside Local packaging. Preserve visible consent, stop controls and protected transport.

To resume, compare the current stable and development trees with the [programme tracker](programme/PROGRAMME_TRACKER.md). Use the [test guide](../android-rescue-local/docs/TESTING.md) to reproduce the affected case with synthetic inputs. Never attach real paths, files, logs, journals or launch URLs to an issue.
