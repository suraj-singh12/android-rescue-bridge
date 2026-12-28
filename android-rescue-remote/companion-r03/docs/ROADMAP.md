# Roadmap after the R0.4 security review

## R0.12 priority order · 28 December 2026

1. Owner runs `bash accept-r012.sh quick` (15–20 minutes, includes the quick synchronisation test), then `sync`, `sync-relay` (phone on mobile data), `sync-1gib` and `sync-off`. Gate: as in the [guide](PHYSICAL_ACCEPTANCE_R012.md).
2. Integration review of the stack #84–R0.12 into `experimental/rescue-remote` ([readiness](INTEGRATION_READINESS_R012.md)).
3. R12-1: measure the engine on real phones: battery per GiB and per idle window, memory on 4 GB devices, startup on cold storage, Android 15+ `dataSync` daily limit with long windows.
4. R12-2: synchronisation from folders the owner reaches only through SAF (restricted variant): needs a different engine input, not available in upstream Syncthing.
5. R12-3: show synchronised folders' contents in the Mac page (browse, open in Finder) and pick single files to restore from `.stversions`.
6. R12-4: collect the licence texts of Syncthing's vendored Go modules and an MPL-2.0 source offer process before any distribution beyond the private kit.
7. R11-1 to R11-3, R10, R9 and R8 items carry forward. G2–G4 stay closed.

Done in R0.12: Syncthing embedded (built from upstream source, reproducible), automatic setup over the paired channel, visible on-demand windows, send-only phone and versioned receive-only Mac, relays through Syncthing's own infrastructure, progress, speed and time left on both sides, ABI-split APKs, kit with the Mac engine and sync phases.

## R0.11 priority order · 28 December 2026

1. Owner runs `bash accept-r011.sh quick` (10–15 minutes), then the extended phases (`storage-all`, `revoke`, `interrupted`, `decline`, `background`, `reboot`, `independent`, `saved`). Gate: as in the [guide](PHYSICAL_ACCEPTANCE_R011.md).
2. Integration review of the stack #84–R0.11 into `experimental/rescue-remote` ([readiness](INTEGRATION_READINESS_R011.md)); bottom-up merges with merge commits.
3. R11-1: persist unfinished folder operations across Mac app restarts.
4. R11-2: real SD cards and document providers; clean up stale upload parts.
5. R11-3: an independent security review before any wider distribution; decide Play eligibility (All files access declaration) or keep the restricted variant for distribution.
6. R10-1 to R10-4 (R10-3 done), R9 and R8 items carry forward. G2–G4 stay closed.

Done in R0.11: all shared storage with consent and per-session approval, restricted variant, whole-folder download, upload, copy and move with conflict choices and controls, put back from the trash, capability negotiation, Syncthing reassessment, integration-readiness report.

## R0.10 priority order · 28 December 2026

1. Owner runs `bash accept-r010.sh smoke` (about 15 minutes: update in place, live recovery, file management), then `manage-stop` and `decline`. Gate: live recovery with the phone untouched and every file verified; no change before Allow; Decline changes nothing; Stop ends an upload at once; uploads on the phone match; trash holds deleted and replaced files.
2. R10-1: real document providers: the phone's external storage, an SD card and one cloud document provider (move support, renaming on clash, free space).
3. R10-2: a trash view with Restore on the phone and on the Mac; clean up stale hidden upload parts after a few days.
4. R10-3: folder copy (today files only) and uploads of whole folders from the Mac.
5. R10-4: battery and memory on a phone during a 30-minute change window and a long live session.
6. R9-1 to R9-4, R8-1 to R8-4 and R7-5 carry forward. G2–G4 stay closed.

Done in R0.10: one app for live recovery and file management, owner approval per change session, separate write grants, verified resumable uploads, dated trash instead of deletion, live desktop browser with previews, search, storage, queue and receipts, Syncthing embedding evaluated and rejected, in-place update from R0.9.

## R0.9 priority order · 28 December 2026

1. Owner runs `bash accept-r09.sh smoke` (about 10 minutes), then `saved`; optionally `offmac`, `providers` + `syncthing`, and the R0.8 phases still open. Gate: saved copy from the real phone, every synthetic file recovered with the phone off, recovery code alone works, page labels saved copies as not current.
2. R9-1: field results for Syncthing-Fork on the test phone (battery, run conditions, relay speed on carriers) and for one owner storage through rclone.
3. R9-2: collect restic's dependency licence texts and decide signing before any wider distribution.
4. R9-3: a Mac-side schedule that runs without the browser page open (launchd user agent), with visible status.
5. R9-4: owner-initiated deletion of a single saved copy and a "release protected copy" action.
6. R8-1 to R8-4 and R7-5 carry forward unchanged. G2–G4 stay closed.

Done in R0.9: saved copies (dead-phone recovery), off-Mac copy, recovery code, retention with unusual-change hold, optional Syncthing, private-network offer ranking.

## R0.8 priority order · 28 December 2026

1. Owner runs `accept-r08.sh smoke`, then `independent` in both directions, `wake`, `reboot`, `unavailable` and one `extended` run; `fallback` only where `independent` failed. Gate: zero phone actions after consent, Stop works while locked, restart plus one unlock resumes, instant wake under a minute while dozing, results recorded per network type.
2. R8-1: measure real carriers and home routers: IPv6 availability, NAT type, port-mapping support, ntfy.sh reachability. Replace simulated success rates with field counts.
3. R8-2: NAT64/DNS64 handling for IPv6-only carriers reaching IPv4-only Macs.
4. R8-3: second mailbox operator used together with ntfy.sh (was R7-2; still open), which also splits the per-IP rate budget.
5. R8-4: battery measurement on a phone for fast checks, wakes and the fallback.
6. R7-5 (unchanged): single-file throughput under loss; a Mac-side prompt for each new job.
7. Keep public file relays closed (G2–G4) and the experiment debug-only.

Done in R0.8: R7-1 (forget and stop notices outlive the cache), R7-3 (Mac port mapping, plus IPv6 and ICE-TCP), R7-4 (UnifiedPush instant wake; Firebase rejected). R7-2 partly: retries and rate-limit handling, no second operator yet.

## R0.7 priority order · 27 December 2026

1. Owner runs `accept-r07.sh smoke`, then `reboot`, `unavailable`, `independent` and one `extended` run. Gate: zero phone actions after consent, Stop works while locked, restart plus one unlock resumes, independent-network attempts recorded in both directions.
2. R7-1: repost forget and emergency-stop notices beyond the 12-hour mailbox cache.
3. R7-2: second mailbox operator (self-hosted ntfy or a Nostr relay that permits app data) used together with ntfy.sh.
4. R7-3: NAT-PMP/PCP/UPnP port mapping on the Mac to reach phones behind symmetric carrier NAT.
5. R7-4: optional owner-provided instant wake (Firebase project or UnifiedPush) if 15-minute latency is too slow in practice.
6. R7-5: tune single-file throughput under loss; consider a Mac-side prompt for each new job.
7. Keep public file fallback closed (G2–G4) and the experiment debug-only.


## R0.6 priority order · 27 December 2026

1. G1 remains open. Use the [targeted owner run](PHYSICAL_ACCEPTANCE.md) for relay Stop, locked screen and Wi-Fi resume. Verify real Mac Keychain and Android read-grant recovery and removal on synthetic data. Review accessibility and power use.
2. Record independent assisted direct trials with tiny files across Wi-Fi/mobile, separate homes and carriers in each direction. Record network class, successful or blocked path, verified bytes, duration and consent. No IPs or invitation captures. Establish a measured baseline before any expansion.
3. Resolve G2–G4 and SR-14 before any public fallback. No provider authorisation, account or billing change is part of this work. Review notification, Keystore and hardware binding risks before broader enrolment. Propose versioned preventive local backup independently if warranted.
4. Leave release, integration into Local and deployment gated. [Decision and evidence](../preserved-evidence-r06/README.md).

## Earlier roadmap

The gates are carried over from R0.2. They are owner decisions. R0.4 (`SECURITY_REVIEW_R04.md`) prepared G1 and re-checked G2; it attempted none of them.

| Gate | Status |
|---|---|
| G1 Physical acceptance (`PHYSICAL_ACCEPTANCE.md`) | **Open: ready to run.** One script on an Apple-silicon Mac, about 45 minutes, LAN relay on the Mac, no deployment. |
| G2 Cloudflare terms permit the scoped encrypted relay | Open. The official pages returned HTTP 403 again in R0.4. Zero-billing behaviour on Free is documented; permitted use is not (`relay-worker/docs/TERMS_REVIEW.md`). |
| G3 A free Cloudflare account with no card, created by the relay operator | Open |
| G4 Real-platform quota, memory and error behaviour | Open, after G2 and G3 |

## Next items, in order

| # | Item | Why |
|---|---|---|
| R-1 | Run the R0.4 physical acceptance (`acceptance/accept-mac.sh`); fix what it finds | Converts simulation evidence into physical evidence |
| R-2 | Manual (copy-paste or QR) signaling in the app when no relay is configured | Restores direct connections without any relay; the core already has a pipe signaler |
| R-3 | Enable UDP6 candidates and measure direct success on mobile carriers | Likely raises the direct share on IPv6-capable networks |
| R-4 | Lower minSdk to 29 if R-1 shows no issue | Wider device coverage |
| R-5 | Higher QUIC idle and ICE failed timeouts (for example 30 s) | Survive 20 s blackouts without resuming; app-level resume already covers this |
| R-6 | ~~Per-session lane cap~~ (done in R0.4, SR-03); receiver-side relay window enforcement (SR-15) | Bounds a misbehaving desktop or relay |
| R-6b | Governor meters Durable Object duration (SR-14); required before G3 | Keeps the relay below every Free-plan limit, not only requests and rows |
| R-6c | Desktop stops remaining items after a fatal `revoked`/`expired` (SR-19) | Fewer refused reconnects |
| R-6d | Move to Go 1.27 before Go 1.26 support ends (when Go 1.28 is released); revisit quic-go and gomobile pins then | Stays on a supported toolchain (SR-12) |
| R-7 | App UI: per-file progress, recovered-file list, accessibility review, translations | Product polish |
| R-8 | Desktop app (GUI) on the Go core; notarised macOS build (needs an Apple developer account, owner decision) | Helper usability |
| R-9 | After G2–G4: helper-operated relay deployment guide with `wrangler secret put RELAY_KEY` | Zero-cost relay per helper |
| R-10 | Re-evaluate iroh if a zero-cost iroh relay becomes available | Best raw performance (TRANSPORT_SELECTION.md) |
| R-11 | Only after all gates: plan Local integration (separate issue, separate review) | Out of scope for R0.3 |
