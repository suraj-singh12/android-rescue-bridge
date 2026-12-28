# Integration readiness: experimental Remote stack #84–#90 and R0.12

Prepared 28 December 2026. Updates the [R0.11 report](INTEGRATION_READINESS_R011.md) for R0.12; everything there still applies unless changed below. Nothing here merges, closes or publishes anything.

**Verdict:** ready for **integration review into `experimental/rescue-remote`** as one stack. **Not** ready for release, Google Play, merging into `main` or any contact with Android Rescue Local: the physical gates below are open, every result is host evidence, and the embedded engine's redistribution checklist is complete only for the private kit.

## Branch dependencies

| PR | Branch | Head | Milestone |
|---|---|---|---|
| #84–#89 | as in the R0.11 report | unchanged | R0.5–R0.10 |
| [#90](https://github.com/suraj-singh12/android-rescue-bridge/pull/90) | `feature/r011-storage-integration` | `ee51caeb` | R0.11 storage access, whole folders |
| [#91](https://github.com/suraj-singh12/android-rescue-bridge/pull/91) | `feature/r012-native-syncthing` | see the PR | Integrated synchronisation |

`feature/r012-native-syncthing` was created from `ee51caeb` and contains the whole stack. **Isolation** unchanged: no file under `android-rescue-local/` and nothing in the ADB bridge changes; shared files touched are the records (`docs/HANDOFF.md`, `docs/PROJECT_STATE.md`, `docs/programme/PROGRAMME_TRACKER.md`, `user-docs/`).

## Recommended merge sequence

As in the R0.11 report: review each increment against its parent, merge bottom-up with merge commits (#84 … #90, then R0.12), rerun each increment's host checks. R0.12 adds one build prerequisite: `android/scripts/build-syncthing.sh` must run before `assembleDebug` (the build stops with a clear message otherwise; `verifySyncthingEngine` checks the result).

## Superseded decisions and instructions

| Superseded | By | Note |
|---|---|---|
| D-68 (phone side: owner installs Syncthing-Fork, links by device ID, accepts each folder) | D-90, D-92 | Engine inside Companion, configured from the paired channel; Mac side keeps receive-only folders with versions |
| D-78, D-88 (Syncthing not embedded) | D-90 (owner's decision) | Size and resource trade-offs accepted; engine runs only in visible windows (D-91) |
| R0.9 invariant "never accept a Syncthing folder automatically; never start Syncthing unless linked or asked" | D-92, AGENTS.md R0.12 rules | Folders are accepted only from the paired phone's sealed offer |
| Kit `providers` Syncthing download and `syncthing` phase; desktop `/api/sync/link`, `/accept`, `/qr`, `/start` | D-101 | The kit ships the Mac engine; the page has no manual linking |
| R0.8 mailbox as the fallback when direct recovery fails | D-98 | Kept only for a few small files outside synchronised folders |
| Single universal APK | D-100 | ABI splits; debug extracts native code |
| `PHYSICAL_ACCEPTANCE_R011.md` as the current guide | `PHYSICAL_ACCEPTANCE_R012.md` | Older guides stay as history; R0.8–R0.11 kits still pass with R0.12 programs |

## Outstanding defects and limitations

- Synchronisation needs All files access (debug variant only); the restricted variant has none (R12-2).
- The Mac page lists synchronised folders and where they are, but does not browse them or restore single earlier versions (R12-3; Finder and `.stversions` work).
- The engine's ignore file `.stignore` exists in each synchronised phone folder while synchronisation is on (removed when it ends).
- In one host run a stop took 10 s and the engine was killed at the grace limit; later runs stopped in 22–55 ms. Not reproduced; SQLite recovers from a kill.
- Windows are at most 60 minutes; a very large first synchronisation over a slow relay takes several windows (it resumes; the Mac asks again).
- R0.11 limitations carry forward (folder operations in memory, empty folders through the picker, provider moves, stale upload parts).

## Remaining physical acceptance gates

1. **R0.12 quick** (includes the quick synchronisation test), then `sync-relay`, `sync-1gib`, `sync-off`.
2. R0.11 extended phases where not yet run; R0.10 `manage-stop`; R0.9 `offmac`; R0.8 `wake`, `unavailable`, `fallback`.
3. G1 remains formally open.

## Security and release blockers

- All R0.11 blockers stand (G2–G4, Google Play's All files access declaration, signing and notarisation, debug-only features, independent review).
- **Embedded engine licence (MPL-2.0):** the private kit and download set include the licence text, the exact source archive and the build script ([NOTICES](../preserved-evidence-r012/NOTICES.md), [corresponding source](../preserved-evidence-r012/CORRESPONDING_SOURCE.md)). Before any wider distribution: a public source offer that stays available, and the licence texts of Syncthing's vendored Go modules (R12-4).
- **Network:** the engines contact Syncthing's discovery servers and may use its public relays in real use; owners must accept that their devices' IDs and addresses are announced there (Syncthing's standard behaviour; documented in the consent text and guide).

## Rollback strategy

- **Repository:** as in the R0.11 report.
- **Phone:** untick **Keep selected files synchronised** (the engine stops and its ignore files are removed). To remove the engine entirely, install `Companion-R012-restricted.apk` (same package and key; no engine, no All files access); returning to R0.11's APK is not possible because version codes only go up. Remove computer deletes the engine's keys and database.
- **Mac:** files under `<phone>/Synced` and saved copies are never deleted by Android Rescue; **Stop receiving from this phone** or **Forget this phone** ends receiving. An R0.11 kit can be used again with the same pairing (it ignores synchronisation messages).
