# Independent implementation audit — M8 closure

## Method

This audit followed execution paths rather than control existence: loopback API handlers, JavaScript workspace actions, `OperationManager`, `TerminalManager`, storage services, isolated worker preparation, engine acquisition, SQLite state and recovery behavior. It used the 46-test regression suite plus the stateful full-stack harness. It did not use physical hardware; hardware-dependent rows remain explicitly deferred.

## Findings fixed in this audit

| Area | Finding | Resolution |
| --- | --- | --- |
| Terminal usability | Backend PTY resize existed but had no API or workspace control; search/history/split inspection were absent | Added `/api/terminal/resize`, terminal search API, resizable workspace pane, output search, command-history recall and a split/docked preview |
| Loopback API hardening | Host/Origin were not constrained even though the listener is loopback-only | Added loopback Host validation and loopback-only Origin validation before token checks |
| Device identity | A queued worker could start after the selected identity changed, especially before creating a new case | The workspace passes expected fingerprint/hardware serial/model into the isolated worker environment; `prepare_context` refuses startup when the live identity no longer matches |
| Symlink replacement | A former symlink's pinned source could survive after replacement by a regular file/folder | Re-registration clears stale source aliases; regression coverage added |

## Cross-layer verification status

| Requirement area | Audit result |
| --- | --- |
| Device identity for queued/running/resumed work | Improved: worker-start binding plus resume metadata comparison. Mid-run transport replacement remains bounded by ADB failure behavior and central monitor; physical wrong-device testing remains hardware-dependent. |
| Reconnection/transport changes | Central state machine is bounded; stateful same-identity reconnect passes. Real USB/wireless transport migration remains hardware-dependent. |
| Cancellation isolation | Process-group cancellation and independent terminal Ctrl-C have regression coverage; stateful harness closes independent shells. |
| Terminal responsiveness/history/scrollback/resize/search/split | Implemented in bounded browser form. It is not a full terminal emulator; very advanced shell line editing depends on the remote shell/PTY. |
| Concurrent same-case operations | Server rejects simultaneous acquisition writers for the same resolved case; scan/read operations may coexist. |
| Destination collisions | Collision-safe deterministic naming and exact-path pulls have regression coverage, including case-insensitive host collisions. |
| Source files changing during acquisition | Resolved symlink targets are pinned for symlinked selections. Android remains live, so mutation of ordinary files or namespace races cannot be eliminated with ordinary ADB; local verification does not prove source immutability. |
| Scan scalability/memory | Scanning streams NUL-delimited paths and caps rendered rows at 10,000. Large-directory metadata browsing remains bounded at 2,000 entries but incurs per-entry shell cost; measured in the performance closure issue. |
| Bounded retries | Automatic reconnection is bounded; transfer retry is explicit/manual and truthful rather than unlimited hidden retry. |
| Safe shutdown/restart | Active journaled operations restore as interrupted, never completed; regression coverage exists. |
| Operation journal consistency | Journal writes are serialized and atomically replaced. Callable operations are not resumable after process death because code cannot be serialized; they become interrupted. |
| Sensitive-data handling | Loopback token, no-store responses, redacted diagnostic export and no pairing-secret storage are present. Case data remains operator-selected local data. |
| Existing CLI compatibility | `android_rescue.py` remains directly executable; automated regression coverage continues to exercise engine behavior. |
| Loopback API security | Token plus loopback Host/Origin validation are present. Token in the initial local URL is still visible to local processes/browser history by design of the simple launch flow. |

## Genuine constraints retained

- The browser terminal is a PTY-backed operator shell, not a complete xterm emulator.
- Ordinary ADB cannot make a live Android filesystem immutable or eliminate every time-of-check/time-of-use race.
- No physical-device validation is claimed in this audit.
- Callable scans cannot be restored as running after application death because executable closures cannot be safely serialized; they are truthfully marked interrupted.

## Validation commands

```bash
python3 -B -m unittest discover -s tests -v
python3 scripts/run_stateful_acceptance.py --output /tmp/android-rescue-stateful-evidence --small-files 12
```

## Engineering consolidation (2026-12-13)

Reviewed the owner-accepted `f617a3e75f3a0958782182a83944f2f2444af7d5` Local tree and both products' repository boundaries. Remote implementation remains independent. The current map is in [Architecture](../ARCHITECTURE.md).

| Area | Finding and decision |
| --- | --- |
| Engine and worker boundary | `android_rescue.py` carries CLI parsing, ADB IO, acquisition and SQLite/reporting. `backend.load_engine` already lets isolated workers reuse those contracts. Splitting the compatibility engine would have wide case/reporting impact. Keep this boundary and test compatibility at existing entrypoints. |
| Connection, operations and terminal | The connection monitor owns verified generations, the scheduler owns process groups and the terminal manager owns independent PTYs. Retirement and cancellation propagate through those boundaries. Keep identity, transport and terminal lifetimes distinct. Existing interruption, reconnect and terminal isolation suites cover the seams. |
| Storage and catalog | Two informational browsing handlers closed their temporary service only on success. Both now close it on failure as well. Category discovery retains a revisioned catalog and re-probes only reviewed files. Keep canonical alias confinement and #49's executable-shell protocol. |
| Transfer admission and worker | Browser attestation duplicated an explicit start and leaked into both REST and inline admission. Remove that gate and keep the token, immutable scope, authorization and coverage checks. The worker and API share the durable journal. Keep publication reconciliation, SHA-256 receipts, local collision handling and the existing SQLite schemas. |
| Frontend | The concatenated scripts share state and render helpers. Reuse the R3.1 control and existing mixed-selection handling. Track a pending start against its exact review to keep it independent of a later draft. Defer module migration until there is a demonstrated need. |
| Tests and evidence | Historical comparison runners required a baseline, wide fixtures or video. Reuse their loopback fixture in a short, pinned Chromium suite. CI keeps the separate full-stack native shell run, the macOS regression suite and extracted app smoke. Archive heavier comparison and performance procedures as reproducible historical evidence. |
| Packaging and provenance | The previous builder copied whole local directories, overwrote a caller path and duplicated bundle version fields. Stage an allowlisted payload from committed source, protect existing output and derive product metadata from one version. Version CLI compatibility separately. Verify member content, modes, terminal asset hashes, licenses and both extracted launchers. |
| Release and permissions | GitHub branch summaries showed both branches unprotected, with no visible rulesets or configured deployment environments. The workflow now validates exact successful release-branch CI and provenance before tag creation. The owner must configure administrative protections and distribution terms. [Owner settings](RELEASING.md#repository-settings-for-the-owner) |
| Privacy and distribution | Workspace token, Host/Origin, terminal sandboxing, device permissions and case-local data remain explicit boundaries. Keep fixture screenshots and artifacts in CI for review. The app bundle remains unsigned and unnotarized, with Python/ADB prerequisites. Native installation, physical transport and wider distribution approvals remain owner checks. |

Potential future work includes splitting the additional compatibility engine responsibilities when a change needs that seam, qualifying Intel and Safari on owner hardware and reducing large-catalog work only when a representative workload demonstrates a bottleneck. Preserve versioned data and operator behavior in any such work.
