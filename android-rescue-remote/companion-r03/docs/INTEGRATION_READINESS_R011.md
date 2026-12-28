# Integration readiness: experimental Remote stack #84–#89 and R0.11

Prepared 28 December 2026 for an integration review of `experimental/rescue-remote`. Nothing here merges, closes or publishes anything.

**Verdict:** ready for **integration review into `experimental/rescue-remote`** as one stack. **Not** ready for release, Google Play, merging into `main` or any contact with Android Rescue Local: the physical acceptance gates below are open and every result is host evidence.

## Branch dependencies (verified with `git merge-base --is-ancestor`)

Each branch strictly contains the previous one; all target `experimental/rescue-remote` at `2bb79e04`, which is not part of `main`.

| PR | Branch | Head | Commits over parent | Milestone |
|---|---|---|---|---|
| [#84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84) | `redesign/r0.5-companion` | `6b3478f3` | 2 | R0.5 Companion redesign, evidence |
| [#85](https://github.com/suraj-singh12/android-rescue-bridge/pull/85) | `feature/r06-recovery` | `45e015c9` | 4 | R0.6 personal recovery |
| [#86](https://github.com/suraj-singh12/android-rescue-bridge/pull/86) | `feature/r07-persistent-recovery` | `6d429ebd` | 3 | R0.7 ongoing recovery |
| [#87](https://github.com/suraj-singh12/android-rescue-bridge/pull/87) | `feature/r08-internet-reliability` | `df84794f` | 6 | R0.8 internet reliability |
| [#88](https://github.com/suraj-singh12/android-rescue-bridge/pull/88) | `feature/r09-recovery-engines` | `d6d08d2a` | 3 | R0.9 saved copies |
| [#89](https://github.com/suraj-singh12/android-rescue-bridge/pull/89) | `feature/r010-unified-recovery` | `0154aebf` | 3 | R0.10 live recovery and file management |
| [#90](https://github.com/suraj-singh12/android-rescue-bridge/pull/90) | `feature/r011-storage-integration` | see the PR | 3 | Storage access, whole folders, readiness |

**Isolation:** across the whole stack, no file under `android-rescue-local/` changes and nothing in the ADB bridge (`android-rescue-remote/` outside `companion-r03/`) changes except `android-rescue-remote/README.md` (#85, a pointer). Shared repository files touched: root `AGENTS.md` and `docs/SOP.md` (#84, #85: reading order and evidence rules), `docs/HANDOFF.md`, `docs/PROJECT_STATE.md`, `docs/programme/PROGRAMME_TRACKER.md` and `user-docs/` (records, every milestone).

## Recommended merge sequence

1. Review each increment against its parent (compare links in the handoff), oldest first. Review comments land on the PR they concern; later branches are rebuilt by merging the fixed parent forward (never force-push).
2. Merge **bottom-up into `experimental/rescue-remote`**: #84, then #85, …, then R0.11, each with a merge commit (fast-forward is possible but merge commits keep each milestone revertible). After each merge, retarget the next PR's base so its diff stays the single increment, and rerun that increment's host checks.
3. Equivalent shortcut after review: merge only the R0.11 branch, which contains the whole stack; the individual PRs then close as included. This loses per-milestone revert points, so step 2 is preferred.
4. Never merge `experimental/rescue-remote` into `main` or `dev` as part of this; Local stays independent.

## Superseded decisions and instructions

| Superseded | By | Note |
|---|---|---|
| R0.4 invariant "read-only recovery, closed op set hello/list/get/ping" | D-74 (R0.10), D-87 (R0.11) | A closed change set exists only in owner-approved windows; read windows still refuse it |
| "The app requests no storage permissions" (R0.4–R0.10 AGENTS, manifest policy) | D-81 | Only for the experimental debug variant; restricted and release unchanged; policy enforces per variant |
| D-78 storage reason (Syncthing not embedded) | D-81, D-88 | The decision stands for other reasons |
| R0.10 "copy files one by one" | D-84 | Whole-folder operations |
| D-51, D-63, D-71 (package and key choices) | D-79, D-89 | `.r09` with the R0.9 key since R0.10; in-place updates |
| R0.5–R0.9 owner guides | `PHYSICAL_ACCEPTANCE_R011.md` | Older guides stay as history; their kits still run (R0.8–R0.10 kits pass with R0.11 programs) |

Duplicated implementation reviewed: none found that needs removal. Each kit (`acceptance/r07`…`r011`) is a self-contained snapshot for its own evidence; only the newest is delivered. `deskapp/live.go` and `tree.go` share one transfer queue; `phone.DirSource` and `SharedSource` share one implementation.

## Outstanding defects and limitations

- Folder operations live in memory on the Mac: a restart of the Mac app loses unfinished groups (files already transferred stay; start again).
- The browser's folder picker cannot send empty folders; drag and drop can.
- With chosen folders (SAF), moving a folder inside one folder uses the storage provider's move; a provider without it makes that move Incomplete (copy, then trash, still works). Provider behaviour is untested on devices.
- Stale hidden upload parts are not cleaned up automatically.
- Old R0.7–R0.9 kits reuse their work folders; run them in fresh folders (documented, test tooling only).

## Remaining physical acceptance gates

Open owner gates, in suggested order (each phase is in the R0.11 kit or the earlier kits):

1. **R0.11 quick** — update, pairing reuse, live browsing, download, approved folder operations.
2. **R0.11 extended** — `storage-all`, `revoke`, `interrupted`, `decline`, `background`, `reboot`, `independent`, `saved`.
3. R0.10 `manage-stop`; R0.9 `offmac`, `syncthing`; R0.8 `wake`, `unavailable`, `fallback` where needed.
4. G1 (R0.4 physical acceptance) remains formally open; R0.11 quick covers most of its intent.

## Security and release blockers

- **G2–G4** (relay terms, account, platform quotas) stay closed: no deployment.
- **Google Play:** All files access requires the Permissions Declaration Form and approval for a permitted core use; not submitted. Restricted variant avoids it.
- **Signing:** builds are signed with a private debug key; release signing, key custody and notarisation of the Mac programs (Apple Developer account, owner decision) are not done.
- **Experimental features are debug-only** (ongoing recovery, wake, fallback, file management, broad storage). A release build would need its own security review and manifest policy decisions.
- **Licences:** collect restic's dependency licence texts before any distribution (R9-2).
- **Independent review:** all reviews so far are self-reviews by the implementing agent.

## Rollback strategy

- **Repository:** `experimental/rescue-remote` is isolated. Revert a milestone with `git revert -m 1 <merge commit>` (step 2 above keeps one merge per milestone). Branch heads above are the recorded restore points; no history rewrite.
- **Phone:** versions only go up. To return to the restricted behaviour, install `Companion-R011-restricted.apk` over the experimental one (same package and key, pairing kept) and turn off All files access in Android settings. Never uninstall an app holding the only copy of real data; uninstalling removes pairings, consent and history.
- **Mac:** each kit uses `~/Android Rescue R07`; saved copies and recovered files are never deleted by a newer kit. Keychain items keep their R0.7/R0.9 names. An older kit can be used again with the same pairing (the Mac side is compatible back to R0.8 phones).
