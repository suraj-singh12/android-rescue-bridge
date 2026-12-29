# Android Rescue programme tracker

**R0.12 pairing follow-up · 29 December 2026.** The Mac acceptance filter suppressed the comparison code. The [short-code prototype and test procedure](../../android-rescue-remote/companion-r03/docs/SHORT_PAIRING.md) require matching builds and review. The acceptance launcher now checks the latest private approval, updates the APK in place and verifies installed bytes before pairing. Physical acceptance remains open.


[Project state](../PROJECT_STATE.md) · [Agent handoff](../HANDOFF.md) · [Standing orders](../../AGENTS.md) · [Evidence procedure](../SOP.md)

## Live milestones

**A1-03 short-pairing delivery · 29 December 2026 · [#93](https://github.com/suraj-singh12/android-rescue-bridge/issues/93).** Topic `fix/93-short-pairing-delivery` on `feature/r012-short-pairing` at `623b1984` (#91 and #92 untouched). Source for the candidate artifacts `260e0a10`. Corrections: the first-trust comparison is labelled "Do these match?" and called a visual check on the phone, Mac page and terminal, and the phone labels the typed value "Pairing code"; the kit stops on a locked or unavailable Keychain instead of starting a new pairing; a sync window is done only after this engine run scanned every folder; `TestShortCodeTrustSurvivesCompleteRestart` proves reconnect after a full restart with no code, comparison or prompt. Host only: Go vet, short and race-short (17 packages), network matrix, real ntfy loopback, 98 Android tests, lint 0, three policies, kits R0.12 35/35 and R0.8–R0.11, real private download contract against Engineering HQ (live hold refused, synthetic approved path verified on an isolated test branch). Signed universal APK `d109c3ad…2510` (R0.9 certificate `4f160394…61b1`, version code 12) and Mac client `2e974336…6ec7` built and verified; staging as private release assets is **blocked**: this workspace's GitHub connection cannot upload release assets, so the draft in Engineering HQ has no assets and no candidate record was written. No emulator (no KVM) or physical result. Next: someone with asset-upload access uploads the verified files to that draft, then HQ reviews.

### 28 December 2026 · R0.12 native Syncthing integration and transfer reliability, host-qualified, owner acceptance open

Implementation `12ff0c1d` on `feature/r012-native-syncthing`, stacked on [draft PR #90](https://github.com/suraj-singh12/android-rescue-bridge/pull/90) at `ee51caeb`, which is stacked on #89, #88, #87, #86, #85 and #84. Target `experimental/rescue-remote`. Draft PR: [#91](https://github.com/suraj-singh12/android-rescue-bridge/pull/91). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Syncthing is now built into Companion (owner decision; D-78/D-88 superseded). **One app, one kit:** the debug app carries the unmodified Syncthing v2.2.0 engine, built reproducibly from the official source with 16 KiB alignment; the Mac kit carries the official Mac program. **Automatic setup:** the owner turns on *Keep selected files synchronised*, picks recovery folders, and the Mac configures itself from a sealed, signed offer over the existing pairing; no device ID, QR code, Syncthing page or second app. **On demand and visible:** the engine runs only in a notification with progress, speed, time left and Stop, when the Mac asks (setup, every 6 h, *Synchronise now*) or the owner taps *Synchronise now*, and stops when the Mac has everything, on Stop, off, permission withdrawal, idle or after 60 min. **Safe direction:** phone send-only; Mac receive-only with one year of versions and saved copies; trash, partial uploads and Android/data stay out; control interface on a private Unix socket. **Recovery order:** direct live recovery, then synchronised folders (through Syncthing's relays when needed, any size), then the 16 MB-per-3-hours mailbox only for small files. ABI APKs: arm64 20.70 MB, universal 42.65 MB (R0.11 24.40 MB); install on arm64 ≈ 74 MB. No new permission. ₹0. Host only: Go all packages and race clean (two races fixed), 7 R0.12 Go tests with real Syncthing (direct, private relay, Stop and resume, deletion kept, off and on, removal), 98 Android checks (8 new), lint 0, three policies, kit 35/35, R0.11 29/29, R0.10 19/19, R0.9 14/14, R0.8 9/9; integrated sync of 281 MiB in 8.1 s, 1 GiB in 12–16 s direct and 14 s through a loopback relay, phone engine ≤ 134 MiB peak, ready in 0.34 s; live recovery unchanged (163 MB/s). The Android engine has not run on Android; no emulator, phone, Mac or public-relay result.

[Evidence](../../android-rescue-remote/companion-r03/preserved-evidence-r012/README.md) · [Qualification](../../android-rescue-remote/companion-r03/preserved-evidence-r012/QUALIFICATION.md) · [R0.11 vs R0.12](../../android-rescue-remote/companion-r03/preserved-evidence-r012/PERFORMANCE.md) · [Security](../../android-rescue-remote/companion-r03/preserved-evidence-r012/SECURITY.md) · [Integration readiness](../../android-rescue-remote/companion-r03/docs/INTEGRATION_READINESS_R012.md) · [Licences and source](../../android-rescue-remote/companion-r03/preserved-evidence-r012/NOTICES.md) · [Owner guide](../../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R012.md)

Risks: the engine has not yet run on an Android device (exec from `nativeLibraryDir`, SELinux, sockets are standard for Syncthing-Fork but unverified here); it adds about 50 MB installed and a second Go runtime with its own network stack during windows; Syncthing's public discovery learns the engines' IDs and addresses and relays are volunteer-run with no promised capacity; synchronisation depends on All files access (Play declaration). R0.11 risks carry forward.

**Next gate · owner.** From the delivered kit run `bash accept-r012.sh quick` (15–20 minutes, includes the quick synchronisation test), then `sync-relay` (phone on mobile data), `sync-1gib` and `sync-off`; R0.11 extended phases where not yet run. **Engineering:** integration review of #84–R0.12 ([readiness](../../android-rescue-remote/companion-r03/docs/INTEGRATION_READINESS_R012.md)); R12-1 engine on real phones (battery, memory, Android 15 limits); R12-2 synchronisation without All files access; R12-3 browse synchronised folders and single versions on the Mac; R12-4 public source offer and licence texts before wider distribution. G2–G4 stay closed.

### 28 December 2026 · R0.11 storage access, whole-folder operations and integration readiness, host-qualified, owner acceptance open

Implementation `08ea5f03` on `feature/r011-storage-integration`, stacked on [draft PR #89](https://github.com/suraj-singh12/android-rescue-bridge/pull/89) at `0154aebf`, which is stacked on #88, #87, #86, #85 and #84. Target `experimental/rescue-remote`. Draft PR: [#90](https://github.com/suraj-singh12/android-rescue-bridge/pull/90). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Completed file management and prepared the stack for integration review. **Whole folders:** download, upload, copy and move with structure and empty folders, keep both, skip or confirmed replace (land-then-swap, old file to the trash), pause, resume, cancel, retry, overall and per-file progress, receipts; Done only when everything arrived. **Put back** from the trash. **All shared storage** in the experimental variant through Android's All files access: chosen in My Devices with informed consent, used only in windows the owner approves (view-only or changes, ≤ 60 min), Android/data and Android/obb refused, revoked within about 2 s when the setting is turned off; every install and update starts with chosen folders; unattended recovery unchanged. A restricted variant without the permission. Capability negotiation keeps R0.10 phones and Macs working. Syncthing reassessed with an on-demand prototype and still not embedded (+41 MB per ABI, second network stack). Integration-readiness report for #84–#89. ₹0. Host only: Go all packages and race clean (one race found and fixed), 14 R0.11 Go tests, 90 Android checks (6 new), lint 0, three manifest policies, kit 29/29, R0.10 19/19, R0.9 14/14, R0.8 9/9, 13 desktop captures, 5 new phone screens in 5 configurations; folder stress 5,004 files + 256 MiB in 66 s at 50 MiB; no regression against R0.10. No emulator, phone, Mac or real-network result.

[Evidence](../../android-rescue-remote/companion-r03/preserved-evidence-r011/README.md) · [Qualification](../../android-rescue-remote/companion-r03/preserved-evidence-r011/QUALIFICATION.md) · [Security](../../android-rescue-remote/companion-r03/preserved-evidence-r011/SECURITY.md) · [Integration readiness](../../android-rescue-remote/companion-r03/docs/INTEGRATION_READINESS_R011.md) · [Syncthing decision](../../android-rescue-remote/companion-r03/preserved-evidence-r011/SYNCTHING_INTEGRATION.md) · [Owner guide](../../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R011.md)

Risks: All files access is a powerful permission; during an approved broad window with changes a compromised Mac can rearrange all shared storage (recoverable, nothing erased); Google Play would require a declaration and approval for it; real SD cards and providers are untested; unfinished folder operations do not survive a Mac app restart. R0.10 risks carry forward.

**Next gate · owner.** From the delivered kit run `bash accept-r011.sh quick` (10–15 minutes), then the extended phases (`storage-all`, `revoke`, `interrupted`, `decline`, `background`, `reboot`, `independent`, `saved`). **Engineering:** integration review of #84–R0.11 ([readiness](../../android-rescue-remote/companion-r03/docs/INTEGRATION_READINESS_R011.md)); R11-1 persist folder operations across Mac restarts; R11-2 real SD cards and providers; R11-3 independent security review and the Play decision. G2–G4 stay closed.

### 28 December 2026 · R0.10 unified live recovery and file management, host-qualified, owner acceptance open

Implementation `4ce442a7` on `feature/r010-unified-recovery`, stacked on [draft PR #88](https://github.com/suraj-singh12/android-rescue-bridge/pull/88) at `d6d08d2a`, which is stacked on #87, #86, #85 and #84. Target `experimental/rescue-remote`. Draft PR: [#89](https://github.com/suraj-singh12/android-rescue-bridge/pull/89). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

One Companion app for live recovery and owner-approved file management. **Live recovery**: the Mac browses the phone's shared folders, sees free space, searches, previews pictures and text, and downloads with SHA-256 receipts, retry and cancel, without touching the phone and with every change refused. **File management**: the Mac asks; the phone shows the request and its owner allows 15, 30 or 60 minutes; the Mac may then upload (resumable, verified on the phone before it appears), create folders, rename, copy, move, replace and delete, only in folders opened for changes, and nothing is erased: delete and replace move items into a dated `.Android Rescue trash`, names never clash. Syncthing embedding evaluated and rejected (all-files access, +41 MB per ABI, continuous service); Syncthing-Fork and the ntfy wake app stay optional. R0.10 updates R0.9 in place (package `.r09`, R0.9 key, version 10). No new dependency or permission. ₹0. Host only: R0.10 Go tests 18 pass (read-only refusal, approval end, revocation during upload, resume, corruption, insufficient storage, malicious names, trash protection, 300 concurrent uploads), all Go packages and race clean, 84 Android checks (13 new), lint 0, both policies, kit rehearsal 19/19, R0.8 9/9 and R0.9 14/14 regressions, 19 desktop captures, 4 new phone renders in 5 configurations. Loopback: download 169 MB/s, upload 181 MB/s, 1,000 uploads in 1.6 s, about 20 MiB per process. No emulator, phone, Mac or real-network result.

[Evidence](../../android-rescue-remote/companion-r03/preserved-evidence-r010/README.md) · [Qualification](../../android-rescue-remote/companion-r03/preserved-evidence-r010/QUALIFICATION.md) · [Security](../../android-rescue-remote/companion-r03/preserved-evidence-r010/SECURITY.md) · [Syncthing embedding](../../android-rescue-remote/companion-r03/preserved-evidence-r010/SYNCTHING_EMBEDDING.md) · [Owner guide](../../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R010.md)

Risks: during an approved window a compromised Mac can rename, move and fill storage down to a 32 MiB margin, and place files the owner might open later (all reversible, nothing erased); real document providers (SD cards, cloud providers) may move or rename differently from the tested fake provider; change requests wait for the phone's next check-in (about 15 minutes, seconds with the optional wake app); a hidden upload part can remain after Stop until that upload resumes. R0.9 risks carry forward.

**Next gate · owner.** From the delivered kit run `bash accept-r010.sh smoke` (about 15 minutes: update, live, manage), then `manage-stop` and `decline`. Accept when: live recovery completes with the phone untouched and every file verified; nothing changes before Allow; Decline changes nothing; Stop ends an upload at once; uploads on the phone match; deleted and replaced files are in the trash. **Engineering:** R10-1 real document providers (SD card, cloud providers); R10-2 a trash view with Restore; R10-3 folder copy and folder uploads; R10-4 battery during change windows; R9 and R8 items carry forward. G2–G4 stay closed.

### 28 December 2026 · R0.9 alternative recovery engines and saved copies, host-qualified, owner acceptance open

Implementation `e74b549c` on `feature/r09-recovery-engines`, stacked on [draft PR #87](https://github.com/suraj-singh12/android-rescue-bridge/pull/87) at `df84794f`, which is stacked on #86, #85 and #84. Target `experimental/rescue-remote`. Draft PR: [#88](https://github.com/suraj-singh12/android-rescue-bridge/pull/88). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Compared six recovery engines and built three prototypes with the real programs ([engines](../../android-rescue-remote/companion-r03/preserved-evidence-r09/ENGINES.md)). Selected **saved copies**: every automatic copy becomes a dated, encrypted restic snapshot of the verified copies, with the phone's SHA-256 inside, a test restore, retention with an unusual-change hold, an optional off-Mac copy (folder, append-only rest-server, SFTP or the owner's own storage through rclone) and a recovery code that opens the copies with stock restic anywhere. Recover from saved copies with the phone off, lost or broken; restores are checked file by file, resume and never replace files. Optional continuous copies with the owner's Syncthing-Fork (receive-only, versions, Syncthing's own relays). Rejected rclone crypt as the store (no versions, deletions propagate, 17× slower than restic over the same WebDAV), Round Sync (last release Sep 2024) and Google Drive via rclone (own Google Cloud client now required); Tailscale/Headscale deferred to offer ranking only. Debug package `.r09` beside R0.8 (signing key not archived); the R0.8 pairing works unchanged with the R0.9 Mac kit. ₹0. Host only: dead-phone restore 342/342 verified in 1.39 s, deletion and mass-rewrite protection, partial copy, interrupted restore, corruption (off-Mac copy restores all), HTTP 507 and append-only refusal, new computer with only the code through rclone WebDAV, Syncthing 48 MiB through a 4 MiB/s private relay and through an encrypted helper after the phone was gone. Go 87 pass, race clean, 71 Android checks, lint 0, both policies, kit rehearsal 14/14, R0.8 rehearsal 9/9, 14 desktop captures. No emulator, phone, Mac, provider or independent-internet result.

[Evidence](../../android-rescue-remote/companion-r03/preserved-evidence-r09/README.md) · [Engines](../../android-rescue-remote/companion-r03/preserved-evidence-r09/ENGINES.md) · [Qualification](../../android-rescue-remote/companion-r03/preserved-evidence-r09/QUALIFICATION.md) · [Security](../../android-rescue-remote/companion-r03/preserved-evidence-r09/SECURITY.md) · [Owner guide](../../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R09.md)

Risks: saved copies need an earlier successful copy, so a phone that never reached the Mac has none; the phone and Mac must be online together for copies unless the owner runs an always-on Syncthing helper (beta); a stolen unlocked Mac can delete local saved copies (an append-only off-Mac server keeps history); losing both the Mac and the written code loses the saved copies by design. R0.8 risks carry forward.

**Next gate · owner.** From the delivered kit run `bash accept-r09.sh smoke` (about 10 minutes), then `saved`; optionally `offmac`, `providers` and `syncthing`, and the open R0.8 phases. Accept when: the real phone's automatic copy becomes a verified saved copy, every synthetic file is recovered with the phone switched off, the recovery code alone restores them, and the page labels saved copies as not current. **Engineering:** R9-1 field results for Syncthing-Fork and one owner storage; R9-2 dependency licence texts before wider distribution; R9-3 a Mac schedule without the open page; R8-1–R8-4 carry forward. G2–G4 stay closed.

### 28 December 2026 · R0.8 internet reliability and faster availability, host-qualified, owner acceptance open

Implementation `6b876ed8`, `98946a87` and review fixes `e30c8b2f` on `feature/r08-internet-reliability`, stacked on [draft PR #86](https://github.com/suraj-singh12/android-rescue-bridge/pull/86) at `6d429ebd`, which is stacked on #85 and #84. Target `experimental/rescue-remote`. Draft PR: [#87](https://github.com/suraj-singh12/android-rescue-bridge/pull/87). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Diagnosed the R0.7 failures from ICE statistics (destination-dependent IPv4 mappings; no UDP). Added dual-stack ICE with IPv6 ranking, Mac-only router port mapping (PCP, NAT-PMP, UPnP) with ICE-TCP, and an opt-in encrypted small-file fallback through ntfy attachments that needs the phone owner's consent. Faster availability: about 5-minute checks while charging and optional UnifiedPush instant wake through the free ntfy app (Firebase rejected: account). Resilience: stale requests ignored after re-consent, forget and stop notices outlive the cache (R7-1), low-battery rule, 429 and 5xx retries. Upgrades R0.7 in place (same package and key). ₹0. Simulation only: exact R0.7 cells 4/8 IPv4-only (unchanged), 7/8 with IPv6, symmetric phones connect with Mac port mapping, UDP-blocked phone over TCP on loopback, fallback recovers small files in 4/4 failing cells and through the real ntfy server. Resilience 7/7. Go 77 pass, race clean, 68 Android checks, lint 0, both policies, kit rehearsal 9/9. No emulator, phone, Mac, router, IPv6 or independent-internet result.

[Evidence](../../android-rescue-remote/companion-r03/preserved-evidence-r08/README.md) · [Qualification](../../android-rescue-remote/companion-r03/preserved-evidence-r08/QUALIFICATION.md) · [Connectivity](../../android-rescue-remote/companion-r03/preserved-evidence-r08/CONNECTIVITY.md) · [Security](../../android-rescue-remote/companion-r03/preserved-evidence-r08/SECURITY.md) · [Owner guide](../../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R08.md)

Risks: double symmetric NAT, or UDP blocking without IPv6 or a mapped TCP port, still has no direct path; only small files arrive by the slow fallback. A phone and Mac behind one public IP share ntfy.sh's rate budget. A leaked wake endpoint allows wake spam (one check-in per 30 s). R0.7 risks carry forward.

**Next gate · owner.** From the delivered kit run `bash accept-r08.sh smoke`, then `independent` in both directions, `wake`, `reboot`, `unavailable` and one `extended` run; `fallback` only where `independent` failed. Accept when: no phone touch after consent, notification with Stop seen, Stop ends the copy, restart plus one unlock resumes, instant wake starts a copy within about a minute, and each network outcome is recorded. **Engineering:** R8-1 field measurements of carriers and routers; R8-2 NAT64; R8-3 second mailbox operator. G2–G4 stay closed.

### 27 December 2026 · R0.7 ongoing recovery, host-qualified, owner acceptance open

Implementation `40595158` on `feature/r07-persistent-recovery`, stacked on [draft PR #85](https://github.com/suraj-singh12/android-rescue-bridge/pull/85) at `45e015c9`, which is stacked on [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84). Target `experimental/rescue-remote`. Draft PR: [#86](https://github.com/suraj-singh12/android-rescue-bridge/pull/86). No merge, deployment, release or account. Local and the ADB bridge are unchanged.

Added opt-in ongoing personal recovery behind explicit consent: a persisted JobScheduler check-in (about every 15 minutes, restored after reboot and first unlock), a sealed public mailbox on the ntfy protocol for availability, requests and ICE signalling, visible serving with Stop, pause, turn off, emergency stop code, 90-day consent, and a loopback Mac app with Quick Rescue, browse, progress, retry and incremental preventive copies. ₹0, no account. Go suite, race, 64 Android checks, lint, both manifest policies and 180 renders pass. Virtual NAT 4/8 direct (symmetric and UDP-blocked phones fail; no internet fallback). Resilience 7/7. 3/3 full recoveries through the real ntfy v2.39.0 server on loopback. Kit command lines 7/7 against a simulated phone. No emulator, phone, Mac or independent-internet result.

[Evidence](../../android-rescue-remote/companion-r03/preserved-evidence-r07/README.md) · [Qualification](../../android-rescue-remote/companion-r03/preserved-evidence-r07/QUALIFICATION.md) · [Connectivity](../../android-rescue-remote/companion-r03/preserved-evidence-r07/CONNECTIVITY.md) · [Security](../../android-rescue-remote/companion-r03/preserved-evidence-r07/SECURITY.md) · [Owner guide](../../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R07.md)

Risks: a stolen unlocked Mac can copy authorised folders until the owner removes it, pauses or uses the stop code; symmetric carrier NAT and UDP-blocked networks cannot connect; without Unrestricted battery use Android may delay checks for hours. R0.6 physical gates are carried forward unchanged.

**Next gate · owner.** From the delivered kit run `bash accept-r07.sh smoke`, then `reboot`, `unavailable`, `independent` and one `extended` run on the Apple Silicon Mac and test phone. Accept when: no phone touch after consent, notification with Stop seen, Stop ends the copy, restart plus one unlock resumes, and independent-network outcomes are recorded both ways. **Engineering:** R7-1 repost forget and stop notices beyond the 12-hour cache; R7-3 port mapping. G2–G4 stay closed.

### 27 December 2026 · R0.6 debug evaluation, G1 open

[Draft PR #85](https://github.com/suraj-singh12/android-rescue-bridge/pull/85) · [Preserved snapshot](https://github.com/suraj-singh12/android-rescue-bridge/tree/b8dde751fe4af08ff1c1d6a6cb23b74a8f38585e/android-rescue-remote/companion-r03/preserved-evidence-r06)

Implementation `f791e82a`, supplemental tests `364fb74c` on `feature/r06-recovery`, stacked on [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84) at `6b3478f3`. Target `experimental/rescue-remote` (`2bb79e04`). No merge, deployment or release. Local and the separate ADB bridge remain unchanged.

Reproduced the initial approval timeout on R0.5. All six real-time host delays through 90 seconds pass after isolating the decision deadline. Added deploy-free private exchange, one-Mac enrolment with owner-started availability, no-clobber recovery and targeted Mac acceptance. 51 Android checks, 135 renders, Go suite and race checks plus two additional mobile tests passed. Virtual direct 1/6, local fallback 6/6, interruption 8/8. No new physical or independent internet result. Owner-reported R0.5 direct copy succeeded. Original repair files and physical ZIP were unavailable.

[Evidence](../../android-rescue-remote/companion-r03/preserved-evidence-r06/README.md) · [Qualification](../../android-rescue-remote/companion-r03/preserved-evidence-r06/QUALIFICATION.md) · [Personal access review](../../android-rescue-remote/companion-r03/preserved-evidence-r06/SECURITY.md) · [Owner instructions](../../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE.md) · [R0.5 hardware account](../../android-rescue-remote/companion-r03/preserved-evidence-r06/R05-PHYSICAL.md)

A clean GitHub checkout of `b8dde751` passed all 152 evidence digests, 135 PNG structure and dimension checks and 342 repository link checks in the changed Markdown. The private package passed clean extraction, all 15 payload digests and Linux listener start and stop. No macOS runtime claim.

**Next gate · owner and engineering.** Run A7, A6 and A5 on the Apple Silicon Mac and Samsung with --resume. Require verified forced-relay bytes, Stop during transfer, locked-screen recovery and a positive verified Wi-Fi resume offset. Then check code comparison, pairing, locked read and removal on both ends. Obtain an independent-network direct receipt separately. Preserve reviewed, sanitised evidence in a new linked run. G2–G4 remain closed to deployment.

### 26 December 2026 · R0.5 Companion evidence preserved

[PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84) is open for owner evaluation on `redesign/r0.5-companion` targeting `experimental/rescue-remote` at `2bb79e04`. The implementation at `7f04cad9` separates setup, private invitation and explicit code comparison so owners can see who has access and reach Stop. [Design decisions](../../android-rescue-remote/companion-r03/preserved-evidence-r05/DESIGN.md) · [Gallery](../../android-rescue-remote/companion-r03/preserved-evidence-r05/gallery/README.md) · [Evidence and digests](../../android-rescue-remote/companion-r03/preserved-evidence-r05/README.md)

* **Host qualification** — Both Android builds, 49 tests per variant, debug lint, manifest policies and Go checks passed. The initial relay run passed 18/25. All failed cases passed on smaller reruns. [Per-run record](../../android-rescue-remote/companion-r03/preserved-evidence-r05/QUALIFICATION.md). Relay maintainer to investigate timing and isolation before relying on concurrency.
* **Owner acceptance pending** — Review 95 native renders and record feedback. Run the [G1 Mac procedure](../../android-rescue-remote/companion-r03/preserved-evidence-r05/PHYSICAL_ACCEPTANCE.md) with synthetic files and record each applicable physical result. No physical or emulator results, merge, publication, installation or deployment. G2–G4 remain open.
* **Continuity** — R0–R0.4 evidence remains in place. Later physical evidence belongs in a new dated entry. The repository [state](../PROJECT_STATE.md) and [handoff](../HANDOFF.md) carry the next steps. The historical Local entries below describe their original milestones.

## Local programme history

Historical record of the product-engineering programme tracked by issue #3. The baselines and pending items below describe the programme at the time of writing. For the current product and maintenance workflow, start with the [repository README](../../README.md) and the [release policy](../../android-rescue-local/docs/RELEASING.md).

## Protected baselines

| Item | Value |
| --- | --- |
| Initial `origin/main` SHA | `a553c65bcb75ca4fd18f662e144b99d12f05e741` |
| Initial integration baseline (`origin/dev`) | `a553c65bcb75ca4fd18f662e144b99d12f05e741` |
| Integrated `dev` SHA at this checkpoint | `e7278c87ac27a4a84220ce9cb761050bc0a53803` |
| `main` mutation policy | No commits, pushes, merges, force-pushes, release PRs or protection changes targeting `main` |

`dev` did not exist at programme start and was created from the recorded `main` baseline without additional changes. Because a branch named `dev` cannot also be a Git ref namespace containing `dev/issue-*` children, implementation branches use `issue-<number>-<milestone>-<short-description>` while preserving the required one-branch-per-issue workflow.

## Issue map

| Milestone | Issue | Branch | PR | Status |
| --- | ---: | --- | --- | --- |
| Parent programme | #3 | n/a | n/a | open |
| M0 baseline audit and architecture | #10 | `issue-10-m0-baseline-architecture` | #12, merged | complete |
| M1 connection reliability | #5 | `issue-5-m1-connection-reliability` | #13, merged | complete |
| M2 operations and terminal | #8 | `issue-8-m2-operations-terminal` | pending | in progress |
| M3 operator interface | #7 | pending | pending | pending |
| M4 storage/scan/fetch | #11 | pending | pending | pending |
| M5 transfer integrity | #9 | pending | pending | pending |
| M6 advanced/history/diagnostics | #4 | pending | pending | pending |
| M7 hardening/package/acceptance | #6 | pending | pending | pending |

## Decisions and rationale

| Date | Decision | Rationale |
| --- | --- | --- |
| 2026-12-06 | Create `dev` from unchanged `main` baseline | Required integration branch did not exist |
| 2026-12-06 | Use `issue-<number>-...` branch names | Git cannot create `dev/issue-*` below an existing `dev` branch ref |
| 2026-12-06 | Select lightweight native Tkinter operator application backed by modular Python services and isolated worker subprocesses | Matches existing standard-library product, avoids heavy runtime dependencies, remains offline-capable, supports macOS packaging and genuine concurrency without replacing proven acquisition logic |

## Baseline test results

- Command: `cd android-rescue-local && python3 -B -m unittest discover -s tests -v`
- Result: 9 tests passed in 0.167 seconds on macOS arm64, Python 3.9.6, no device attached.
- Commands also checked: `python3 -B android_rescue.py --version` and `bash -n android-rescue.command`.
- Raw baseline output is retained in the session evidence workspace and will be copied into the final evidence archive.

## Completed requirements

- Protected integration branch created.
- Parent and milestone issues created.
- Baseline test suite executed.
- Initial architecture decision recorded.
- Generated Python/macOS artifacts removed from source control and ignore rules added.

## Pending requirements

All implementation milestones M1-M7, final validation, demonstration recording, evidence archive and owner acceptance package remain pending.

## Discovered defects and limitations

| Item | Disposition |
| --- | --- |
| No centralized connection manager or explicit health state model | planned in M1 |
| CLI acquisition is predominantly sequential and interactive | planned in M2/M3 |
| No persistent multi-session interactive terminal workspace | planned in M2 |
| Manual browser blocks the menu/process during copies | planned in M2/M4 |
| Copy progress is console-oriented and not exposed as structured operation state | planned in M2/M5 |
| `adb pull` writes destination paths directly rather than using consistently staged atomic promotion | planned in M5 |
| Hashing verifies local output only, not source-to-destination equality | explicitly documented; truthful verification terminology required in M5 |
| Real Android hardware is not available in this development session unless later supplied by owner | final acceptance must disclose this and provide owner-side procedure |

## Evidence locations

Evidence will be organized under `evidence/` in the final delivery archive rather than committed as bulky runtime artifacts. Small documentation screenshots may be committed where appropriate.

## Acceptance readiness

Not ready. Programme is at M0.

## Local workbench follow-up

The owner authorized corrective integration and stable promotion for #63 through #64, #65 and #66. The separate [Send and Install milestone](../../android-rescue-local/docs/OUTBOUND.md) (#67) targets dev only. Native and physical qualification remains outstanding.

## v3.1.0 release preparation

PR #68 integrated reviewed sending and APK installation into dev. The owner accepted the Share workspace, same-phone retry, dialog and Terminal improvements in PR #70 at `9bf404e0e9a15f3ec73c76bc3a5a7b74745bc902`. Merge `a5e91ffba24bdc1d493584e8f1cc54a7568883f8` passed [post-merge CI](https://github.com/suraj-singh12/android-rescue-bridge/actions/runs/50854995729). Issue #69 is closed. See [acceptance](../../android-rescue-local/docs/ACCEPTANCE_69.md) for controlled evidence and outstanding physical checks. Owner acceptance authorizes integration; individual physical test results were not independently recorded. Release preparation and publication are tracked in [#71](https://github.com/suraj-singh12/android-rescue-bridge/issues/71) under the existing protected workflow.

## Remote experimental programme (R0–R0.5)

Separate from Local and not integrated with it. The record and next safe action are in the [preservation record](../../android-rescue-remote/docs/feasibility/PRESERVATION.md).

| Round | Content | State |
| --- | --- | --- |
| R0, R0.1 | Feasibility and pairing/transport addendum | preserved |
| R0.2 | Connectivity prototype | preserved |
| R0.3 | Companion app, Go core (ICE + QUIC), relay v0.3 | preserved |
| R0.4 | Independent security review: 13 defects fixed, 1 procedure correction, 5 open or accepted items. Go 1.26.12. One-script physical acceptance. | branch `experimental/rescue-remote`, local commit on `06f1faa`; physical acceptance (G1) **pending**; relay deployment disabled (G2 open) |
| R0.6 | 2026-12-27 · Direct assisted rescue and owner-started My Devices windows. | Host-qualified; physical acceptance pending. |
| R0.7 | 2026-12-27 · Ongoing personal recovery through a sealed public mailbox. | Host-qualified; physical, Mac and independent-internet acceptance pending. |
| R0.8 | 2026-12-28 · IPv6, Mac port mapping, ICE-TCP, opt-in small-file fallback, fast checks while charging, optional instant wake. | Host-qualified; physical, Mac, router and independent-internet acceptance pending. |
| R0.9 | 2026-12-28 · Saved copies (restic), off-Mac copy, recovery code, optional Syncthing continuous copies; engines compared. | Host-qualified with real engines on loopback; physical, Mac, provider and independent-internet acceptance pending. |
| R0.5 | 2026-12-26 · [Companion owner experience](../../android-rescue-remote/companion-r03/docs/HANDOFF_R05.md), based on experimental `2bb79e04`. | UI implemented and host tested. See linked handoff for relay reruns. Visual and G1 physical acceptance pending with owner. Relay deployment disabled. |
