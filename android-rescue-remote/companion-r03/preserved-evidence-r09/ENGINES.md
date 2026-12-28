# R0.9 · recovery engines compared

28 December 2026. Comparative engineering report for R0.9: which established open-source engines can recover the owner's files when direct connections fail or the phone is gone, at ₹0 and without new accounts. Evidence classes: **source** (primary documentation or code at a pinned commit), **unit** (Go or Android unit tests), **loopback** (the real program on this Linux host), **simulation** (pion virtual networks, R0.8 harness). Nothing here is a physical, macOS, carrier or provider result. [Qualification](QUALIFICATION.md) · [Security](SECURITY.md) · [Mind map](MINDMAP.md)

## The problem R0.8 left

R0.8 reaches the phone directly in 4/8 simulated network pairs on IPv4, 6/8 with Mac port mapping and 7/8 with IPv6 on both ends; elsewhere only small files arrive by the mailbox fallback (about 16 MiB per 3 hours). Every R0.8 path also needs the phone to be **alive and online at recovery time**. A phone that is lost, broken or switched off cannot be recovered at all. The largest gain therefore comes from copies that already exist off the phone, and from a delivery path that does not depend on a direct connection.

## Shortlist (six candidates)

| # | Candidate | Category | Outcome |
|---|---|---|---|
| 1 | Built-in live recovery (R0.8: ICE + QUIC, IPv6, port mapping, mailbox fallback) | Free and open source (ours); ntfy.sh free hosted service with published limits | **Kept** as "Rescue now" |
| 2 | **restic** encrypted, versioned repository on the Mac, optionally copied to an owner-chosen place | Free and open source (BSD-2-Clause) | **Implemented, selected** as the saved-copies engine (prototype P1) |
| 3 | **Syncthing** on the Mac with **Syncthing-Fork** on the phone (receive-only + versioning; Syncthing's own relays) | Free and open source (MPL-2.0); public relay pool run by volunteers for Syncthing traffic | **Implemented, optional** continuous copies (prototype P2) |
| 4 | **rclone crypt** to owner storage; **Round Sync** on the phone | Free and open source (MIT; Round Sync GPL-3.0); storage = owner's existing account with quotas | Prototype P3 measured. **Rejected** as the store; **kept** only as a transport under restic |
| 5 | **Tailscale** Personal / **Headscale** private network | Tailscale: hosted service, account required (proprietary coordination server); Headscale: open source, owner-operated server | **Deferred**: optional interoperability only (offer ranking) |
| 6 | Owner WebDAV / Nextcloud / NAS / USB drive | Existing owner-provided infrastructure | **Covered** as destinations of candidate 2 (folder, `rest:` append-only, `sftp:`, `rclone:` WebDAV) |

Not shortlisted: Kopia (Apache-2.0, comparable to restic; restic chosen for its append-only rest-server, smaller binary and documented JSON CLI, [Kopia v0.23.1](https://github.com/kopia/kopia) last released 16 Jun 2026); Firebase-based push and Cloudflare relays (rejected in R0.7/R0.8 for accounts and billing); Nostr relays (R0.7). The milestone stopped researching once these six gave a defensible decision.

## Primary sources (pinned)

| Fact | Source |
|---|---|
| Syncthing relays: used only when no direct connection exists; slower; end-to-end encrypted; relay sees IP, device ID and traffic volume | [syncthing/docs users/relaying.rst @cf0a413](https://github.com/syncthing/docs/blob/cf0a41313e37e0acdd237c60da0a8464c5ca1724/users/relaying.rst) |
| Receive-only folders "useful for … backup destinations"; remote changes, including deletions, are applied | [foldertypes.rst @6d93f3a](https://github.com/syncthing/docs/blob/6d93f3a1cebce4a30591850e4662c6ac715db4d7/users/foldertypes.rst) |
| Staggered versioning keeps replaced and deleted files in `.stversions` | [versioning.rst @8a1eea3](https://github.com/syncthing/docs/blob/8a1eea3ffe0da69dd371a5b9ccb45b8c5063069a/users/versioning.rst) |
| Untrusted (encrypted) devices: **"should still be considered beta / testing only"**; a trusted device can sync from an untrusted one without meeting the original sender | [untrusted.rst @36f6be3](https://github.com/syncthing/docs/blob/36f6be3d7128dbc14fdd67f5bf1dcee92bf306d6/users/untrusted.rst) |
| Official syncthing-android archived (last push 3 Dec 2024); Syncthing-Fork active (v2.2.0.2 on 15 Dec 2026, v2.2.1.0-rc.1 on 20 Dec 2026), MPL-2.0, on F-Droid | GitHub API, [researchxxl/syncthing-android README @72d80c1](https://github.com/researchxxl/syncthing-android/blob/72d80c1bf3c1cee1a7b5778c99dd5c3dc8b920b0/README.md) |
| restic: multiple keys per repository (`key add`), encryption design | [restic doc/070_encryption.rst @75f92f2](https://github.com/restic/restic/blob/75f92f22d9e8966216797e1601d65b55b73c9c18/doc/070_encryption.rst) |
| restic restore `--verify`, `--overwrite if-changed` verifies and restores only mismatching parts | [050_restore.rst @28d802d](https://github.com/restic/restic/blob/28d802df8c5ba169bd4bc2bfdc82bfc4ec931c80/doc/050_restore.rst) |
| restic retention (`--keep-within`, `--keep-daily` …, `--keep-tag`) | [060_forget.rst @479cf1f](https://github.com/restic/restic/blob/479cf1fb3df4d925507ab59b6cb4c97a919e77d1/doc/060_forget.rst) |
| restic `check --read-data-subset` | [045_working_with_repos.rst @edd3654](https://github.com/restic/restic/blob/edd3654c0a0d1b8cac3dd77ad3554a32c5b77dfb/doc/045_working_with_repos.rst) |
| restic backends: local, SFTP, REST server, rclone | [030_preparing_a_new_repo.rst @4797768](https://github.com/restic/restic/blob/4797768ba954e865b9d4ee1fa17d4e75db60e7f2/doc/030_preparing_a_new_repo.rst) |
| rest-server `--append-only` "prevents deletion and modification of existing backups"; `--max-size` | [rest-server README @6a279db](https://github.com/restic/rest-server/blob/6a279db962530013fda8ce2b482d1b6bd9008b84/README.md) |
| rclone crypt: XSalsa20-Poly1305 data, EME file names, scrypt key | [rclone docs crypt.md @1583cce](https://github.com/rclone/rclone/blob/1583cce1e28340e5d064ed955179f5f2b31e7757/docs/content/crypt.md) |
| **rclone's shared Google Drive client_id "is being retired and will stop working during 2026"; creating your own is "now required"**, which means a Google Cloud project, consent screen and publishing (or 7-day grants in testing); 750 GiB/day upload limit | [rclone docs drive.md @02bbeea](https://github.com/rclone/rclone/blob/02bbeea9923b9027fa30e6d2e5180e3ffa8798fe/docs/content/drive.md) |
| Round Sync last release v2.5.6 on 10 Sep 2024; README last changed 20 Jan 2025 | GitHub API, [Round-Sync README @771760e](https://github.com/newhinton/Round-Sync/blob/771760e00fe910451ee0b426e9ddf92099f16a9a/README.md) |
| Headscale: self-hosted control server for a single tailnet, "suitable for personal use"; Tailscale's control server is not open source; Android client supported; embedded DERP | [headscale README @ec1e26d](https://github.com/juanfont/headscale/blob/ec1e26d771931bc39d8ab4610e75692ec3157b78/README.md), [clients.md @207d610](https://github.com/juanfont/headscale/blob/207d6102865f8ea9e1347e13ccfe620fe20801ce/docs/about/clients.md), [features.md @7ed5a8a](https://github.com/juanfont/headscale/blob/7ed5a8af8afb3d85c52a87414220d3475f91c07b/docs/about/features.md) |
| ntfy.sh limits used by the R0.8 fallback | [ntfy config.md @cf43366](https://github.com/binwiederhier/ntfy/blob/cf43366c70c33e63ef145a9478cef8b8929605de/docs/config.md) (unchanged from R0.8) |

**Not verified:** Tailscale's current pricing and personal-plan eligibility. `tailscale.com/pricing`, `rclone.org` and `docs.syncthing.net` returned HTTP 403 from this environment; the GitHub-hosted sources above were used instead. Tailscale is therefore treated only as "an account the owner may already have", never as a dependency. Provider free-storage sizes (OneDrive, Dropbox, Koofr and others) were not checked and are not quoted.

## Prototypes and measurements

### Equal workload

One synthetic phone dataset for every engine: 40 photos (83–980 KiB), 1,000 small documents (1–8 KiB) and one 256 MiB video, 1,041 files, 281.1 MiB of random (incompressible) data. Linux amd64 host, loopback and local disk. Raw rows: [bench-engines.csv](results/bench-engines.csv) (restic, rclone), [bench-syncthing.csv](results/bench-syncthing.csv). Scripts: [`bench/r09/bench.py`](../bench/r09/bench.py), `TestR09BenchSyncthing` in [`internal/stsync/bench_test.go`](../core/internal/stsync/bench_test.go).

| Measure | restic, local folder (P1) | restic through rclone WebDAV | rclone crypt through the same WebDAV (P3) | Syncthing direct (P2) | Syncthing via relay, 4 MiB/s per session (P2) |
|---|---|---|---|---|---|
| First copy | 2.09 s | 1.94 s | 33.6 s | 2.55 s | 69.9 s (4.0 MiB/s) |
| CPU, peak memory (copy) | 3.7 s, 263 MiB | 3.9 s, 282 MiB | 2.4 s, 99 MiB | Mac 3.9 s / 73 MiB; phone side 2.5 s / 95 MiB | Mac 5.8 s / 74 MiB; phone side 4.3 s / 137 MiB |
| Stored size | 281 MiB | — | 281 MiB | 281 MiB plus versions | same |
| Unchanged rerun | 0.71 s, nothing stored | — | 0.17 s | continuous | continuous |
| Rename + 5 deletions + one 300 KiB edit | 356 KiB stored; the rename is deduplicated | — | rename uploads the file again (83 KiB) | edit and deletions moved to `.stversions` | same |
| Deleted files still recoverable | yes, from the earlier saved copy | yes | **no** after `rclone sync` without `--backup-dir` | yes, from `.stversions` (1 year) | yes |
| Time to first file (one document) | 0.69 s | — | 0.09 s | n/a (files arrive as they sync) | n/a |
| Restore everything | 1.25 s, checked by `--verify` | 1.86 s | 11.3 s | n/a | n/a |
| Interrupted large transfer | restore: a stopped restore resumes with `--overwrite if-changed` (identical result); product-level resume is per batch (`TestR09InterruptedRestoreResumes`). A `backup` stopped after 4 s had stored nothing and the rerun stored the full 1,024 MiB, so restic's own partial reuse is **not** shown here | — | rerun completed; partial reuse not measured | 512 MiB file stopped at 214 MiB; the remaining 298 MiB finished in 18.8 s at 16 MiB/s, so completed blocks were kept | same mechanism |
| File names visible to the storage | no (encrypted repository) | no | no (EME) | n/a on the Mac; on an untrusted helper no | relay sees only encrypted traffic |

### Recovery scenarios (real programs, simulated phone)

| Scenario | restic saved copies | Syncthing | rclone crypt |
|---|---|---|---|
| Phone completely gone after one verified copy | ✓ all 342 files restored and checked against the phone's SHA-256 in 1.39 s (`TestR09DeadPhoneRestore`) | ✓ the Mac's synced folder and its saved copies | ✓ if a copy was made before |
| Phone and Mac never online at the same time | only through an owner's always-on destination (NAS or storage) | ✓ through an untrusted encrypted helper (beta feature): phone → helper, phone removed, Mac decrypts from helper (`TestRealSyncthingUntrustedHelper`) | needs a phone-side engine (Round Sync, unmaintained) |
| Accidental deletion and rewrite on the phone | ✓ earlier copy restores 3 deleted and 1 rewritten file (`TestR09DeletionRewriteAndUnusualChange`) | ✓ `.stversions` keeps both (`TestRealSyncthingReceiveOnlyKeepsVersions`) | ✗ with `sync`; needs `--backup-dir` |
| Ransomware-like mass rewrite | ✓ flagged as unusual; the copy before it is tagged and survives an aggressive retention rule | versions kept for 1 year | ✗ |
| Interrupted copy | ✓ partial saved copy of 328/342 verified files, labelled partial (`TestR09PartialBackup`) | resumes at block level | reruns the file |
| Corrupted storage | ✓ detected by `check` and per-file SHA-256; damaged files never published; off-Mac copy restores all 341 (`TestR09CorruptedSavedCopy`) | not measured | not measured |
| Storage exhausted | ✓ HTTP 507 from rest-server `--max-size`: copy refused, existing copy intact and restorable; owner's storage limit refuses cleanly (`TestR09AppendOnlyServerAndQuota`) | not measured | not measured |
| Compromised Mac tries to delete the off-Mac copy | ✓ refused by an append-only rest-server | n/a | ✗ (credentials allow deletion) |
| Mac lost; new computer with only the recovery code | ✓ 342 files through rclone WebDAV in 1.76 s (`TestR09RcloneWebDAVNewMac`) | needs the folder password and a new Syncthing setup | ✓ with the crypt password |
| UDP-blocked or double-symmetric-NAT networks (large files) | depends on the ingest path | ✓ relay path proven with real software on loopback (48 MiB through a 4 MiB/s private relay, `TestRealSyncthingThroughRelayOnly`); relays need only outbound TCP from both sides (source) | ✓ HTTPS to the provider |

### Setup, applications and accounts

| | Built-in live | Saved copies (restic) | Off-Mac copy | Syncthing | rclone cloud | Tailscale / Headscale |
|---|---|---|---|---|---|---|
| First-use owner actions | done in R0.7/R0.8 | 2 on the Mac (turn on, write code) + 1 on the phone (allow scheduled copies) | 1 (folder path) + replace code | phone: install app, add Mac by QR, share folder; Mac: link ID, accept folder (about 6) | rclone setup for an existing account (about 5) | install app and sign in on both, or run a server |
| Extra apps | none | none (restic in the kit) | none | Syncthing-Fork on the phone; Syncthing on the Mac (downloaded by the kit) | rclone (downloaded) | Tailscale app on both |
| New account | none | none | none | none | none if the owner already has one; Google Drive needs a Cloud project | Tailscale: identity-provider login; Headscale: owner server |
| Repeat recovery actions | choose phone, Quick Rescue | choose phone, Recover from saved copies, choose date, Recover | same, source "away from this Mac" | none for syncing; restores through saved copies | as saved copies | as built-in live |
| Phone battery | R0.8 check-ins | one copy per schedule, Wi-Fi/charging rules on the phone | none on the phone | a second resident sync app (its own run conditions) | none | resident VPN |
| Added package size | — | kit +37 MiB unpacked (12 MiB compressed); APK unchanged in size class | none | +36 MiB (Syncthing) downloaded on demand | +88 MiB (rclone) on demand | — |

## Decisions

1. **Saved copies with restic are the primary new capability** (D-64–D-67). They are the only option that recovers a dead phone with no new account, no new phone app and no change to the phone's trust model. They add versions, deduplication, encryption at rest, verification, retention and a recovery code that works without Android Rescue.
2. **Syncthing is the optional answer for large files on restrictive networks** (D-68). It uses Syncthing's own relays for Syncthing's own traffic, keeps every version on the Mac, and needs no account. It needs a second app on the phone with broad storage access, and copies only while both devices are on (unless the owner adds an always-on encrypted helper, a beta feature). It is never enabled silently.
3. **rclone stays only as a transport** under restic for storage the owner already has (D-69). rclone crypt alone propagates deletions, re-uploads renames and took 17× longer than restic for the same 1,041 files over the same WebDAV server. Round Sync is not maintained enough to depend on. Google Drive through rclone is technically possible but operationally unsuitable now that a personal Google Cloud OAuth client is required.
4. **Tailscale and Headscale are deferred** to passive interoperability (D-70): if both devices already run them, the built-in path keeps their `fd7a:115c:a1e0::/48` addresses in short offers. No account, server, VPN profile or app is added; Android allows one active VPN at a time, so requiring one could break the owner's other VPN.
5. **No public relay or mailbox gains new uses** (D-72). The R0.8 fallback budgets are unchanged.

## Recommended final architecture

```text
            ┌──────────── how copies leave the phone (ingest) ────────────┐
 Phone  ──▶ │ 1. Built-in: Mac pulls verified copies (R0.7–R0.8 direct,   │
            │    IPv6, port mapping, small-file mailbox fallback)          │
            │ 2. Optional: Syncthing-Fork → Mac Syncthing (receive-only,   │
            │    versions; Syncthing relays when no direct path)           │
            └────────────────────────────┬─────────────────────────────────┘
                                         ▼
                Mac: local copies (never replaced) ─▶ saved copies (restic, encrypted,
                dated, deduplicated, verified by test restores, retention with a hold
                after unusual changes)
                                         │ restic copy (owner's choice)
                                         ▼
                Off-Mac copy: USB drive · NAS (append-only rest-server or SFTP) ·
                existing storage through rclone — own key, same recovery code
                                         │
                                         ▼
 Recovery: "Rescue now" (live phone)  ·  "Recover from saved copies" (any date, phone not needed)
           · new computer: restic + recovery code
```

One small interface, `saved.Source` (versions, manifest, restore), serves the Mac repository and the off-Mac copy; live recovery stays in `remote.Runner`. Both write through the same journal, receipts, SHA-256 verification, no-clobber publication, pause, resume and cancel, and appear in the same desktop job list.
