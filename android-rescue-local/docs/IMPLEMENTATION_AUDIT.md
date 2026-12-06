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
