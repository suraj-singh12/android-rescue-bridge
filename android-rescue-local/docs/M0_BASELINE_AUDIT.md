# M0 baseline audit — Android Rescue Local

Date: 2026-12-06  
Baseline: `a553c65bcb75ca4fd18f662e144b99d12f05e741` (`origin/main` and initial `origin/dev`)  
Audited implementation: `android-rescue-local/android_rescue.py` v2.1.1

## Method

The audit read the local `AGENTS.md`, README files, architecture document, launcher, complete Python implementation and synthetic regression suite. It inspected the Git repository for generated artifacts and ran the available no-device checks on macOS arm64 with Python 3.9.6 and ADB 37.0.3 installed. No physical Android device or emulator was attached, so device-transport observations are source/test based rather than physical-device evidence.

## Capability inventory

| Area | Current capability | Audit assessment |
| --- | --- | --- |
| Authorization | Interactive authorization confirmation or `--authorized` | Appropriate boundary; no bypass present |
| Device selection | `adb devices`, serial matching, optional `adb pair`/`adb connect` | Useful but procedural and not a centralized health manager |
| USB/wireless operation | Same serial-based ADB interface once reachable | Functionally preserved, but reconnection and endpoint-change handling are manual |
| Device identity | Manufacturer/model/build/serial properties captured; resume mismatch check | Good foundation; needs stronger active-operation binding and operator-facing mismatch handling |
| Storage discovery | Emulated/user-profile/removable-root discovery with canonical path deduplication | Strong existing foundation |
| Directory navigation | Interactive text manual browser with paging and parent/refresh commands | Useful but blocking, menu-bound and not a first-class GUI workspace |
| Automatic rescue | Comprehensive auto mode including storage, APKs, permitted app archives, providers, metadata, bugreport and hashes | Valuable acquisition engine to preserve |
| Selective rescue | Category/menu-driven prioritized acquisition | Useful but sequential and console-centric |
| Individual fetch | Manual browser can copy file/subtree | Exists, but requires navigating a blocking menu and restarting scan/copy workflow |
| Scan lifecycle | Streaming NUL-delimited `find` output; partial scan errors recorded | Good memory behaviour for full scans, but no persistent scan lifecycle UI, cancellation model or staleness presentation |
| Transfers | Batched `adb pull`, individual retry after batch failure, exact-path pulls for collision-safe names | Useful foundation; lacks structured lifecycle, cancellation integration, classified retries and consistent atomic staging |
| Retry/resume | File-level resume; done rows skipped only when local size and SHA-256 match | Sound local recovery design; must remain honest that this is not byte-offset or source-side resume |
| SQLite state | WAL database with storage file/artifact status and integrity table | Useful durable foundation; needs migration-aware extension for operations/attempts |
| Path mapping/collisions | Destination mapping, stable collision suffixes and case-insensitive lookup handling | Important existing protection to preserve |
| APK handling | Inventory and base/split APK preservation | Legitimate and useful; integrate into advanced operations |
| App data | `run-as` archive only where Android permits, with TAR validation and receipts | Correct security posture; preserve without expansion |
| Providers | Best-effort content query exports | Legitimate and permission-dependent; expose limitations clearly |
| Diagnostics | Metadata and optional bugreport | Useful, but operator-facing connection diagnostics are minimal |
| scrcpy | Optional independent interactive access | Appropriate optional dependency; absence must not block unrelated work |
| Case history | Cases exist on disk and can be resumed by path | No organized application-level history or inspection workspace |
| Error handling | Logs, failure CSV and summary exist | Good reporting base; needs clearer operator recovery guidance |
| CLI/menus | Comprehensive but terminal-driven | Preserve compatibility, but not sufficient as the primary operator experience |
| Installation/launching | `.command` launcher plus prerequisites | Simple for technical users, but not yet a polished Mac application experience |
| Tests | 9 synthetic unit/regression tests | Valuable but narrow; no UI/concurrency/terminal/connection lifecycle coverage |

## Architecture findings

1. `android_rescue.py` is a large 2,272-line monolith combining process control, acquisition logic, state persistence, reporting and interactive UI. It is understandable but difficult to extend safely for concurrent operator workflows.
2. Existing acquisition algorithms are worth preserving. A wholesale rewrite would create unnecessary regression risk.
3. A GUI implemented inside the same sequential call stack would inherit blocking behaviour. Operations need independent execution contexts.
4. Standard-library-only implementation is a major product asset. Heavy Electron/web-service dependencies would be disproportionate for an offline macOS utility.
5. Tkinter is available with the system Python on the target macOS environment and can provide a native, lightweight desktop workspace. It is not visually sufficient by itself; careful layout, spacing, native controls and progressive disclosure are required.
6. Worker subprocesses are the safest initial concurrency boundary for existing acquisition passes: they isolate blocking ADB calls, allow cancellation by process termination, and avoid unsafe shared stdout/progress state. Finer-grained scan/browser operations can use supervised worker threads where subprocess isolation is unnecessary.
7. SQLite WAL already supports multi-process reader/writer patterns better than a naive single-file write model, but schema updates and transactions must remain short and migration-aware.

## Selected target architecture

The product will use a lightweight native macOS/Tkinter operator application backed by modular Python services:

- `connection.py` — centralized connection discovery, identity, verification, health monitoring and reconnection policy.
- `operations.py` — operation registry, lifecycle states, cancellation, bounded concurrency and subprocess supervision.
- `terminal.py` — PTY-backed interactive ADB shell sessions with independent lifecycle and scrollback.
- `worker.py` — CLI-controlled worker entry point for isolated acquisition passes using the proven acquisition engine.
- `browser.py`/`transfers.py` — storage enumeration, scan and targeted fetch services added incrementally.
- `app.py` — native operator workspace using sidebar navigation, persistent operation centre and task-focused pages.
- `android_rescue.py` — preserved compatibility CLI and reusable acquisition engine; targeted hardening rather than speculative replacement.

This is a product architecture decision, not a cosmetic reorganization. It preserves existing CLI behaviour while adding a graphical primary path.

## Principal defects and gaps to resolve

- No centralized connection state machine; the CLI treats a successful device selection as connection success.
- No explicit health monitoring, reconnection policy, wrong-device protection during active operations or operator-facing recovery flow.
- No concurrent operation engine or bounded subprocess lifecycle management.
- No genuine persistent interactive terminal; users must leave the product and use a shell manually.
- Manual browsing/copying is blocking and console-oriented.
- No graphical operation centre; navigation away from a running operation is impossible because operations own the terminal.
- No structured scan cancellation/staleness model.
- Transfer lifecycle and retry semantics are implicit rather than queryable operation state.
- `adb pull` destination writes are not consistently staged and atomically promoted.
- Existing hash terminology can be misunderstood as source verification unless carefully qualified.
- No rescue-history workspace or redacted diagnostic export.
- No CI workflow, issue/PR templates or complete professional documentation suite.
- Generated `.DS_Store` and `__pycache__` artifacts were tracked in Git; removed in the M0 branch.

## Security and privacy observations

- The implementation correctly avoids root exploits, lock bypass, credential extraction and hidden access.
- `run-as` use is constrained to Android-permitted packages and is explicitly disclosed.
- Provider/bugreport outputs may be sensitive and must remain explicitly selected and locally stored.
- Terminal implementation must never replay prior commands after reconnection and must handle control sequences safely in the host UI.
- Logs and diagnostics need redaction rules before export.

## Baseline validation

- Synthetic regression suite: **9/9 passed**.
- `python3 -B android_rescue.py --version`: passed, reported 2.1.1.
- `bash -n android-rescue.command`: passed.
- Real-device USB/wireless behaviour: not tested; no authorized physical device was attached.

## Acceptance contract

The final candidate must be evaluated against measurable evidence in these categories:

1. Correctness: existing synthetic suite plus new focused regression tests pass.
2. Connection: explicit states are observable; unauthorized/offline/multi-device/wrong-device cases are not misrepresented.
3. Concurrency: at least one transfer/scan and one terminal session can operate independently; closing/interruption of one does not terminate the other.
4. Transfer recovery: interrupted eligible work resumes without recopying verified completed files; partial/corrupt output is not represented as complete.
5. Interface: all major workflows are reachable in the running application with persistent operation visibility and understandable recovery states.
6. Integrity: local verification, source-to-destination verification availability and unavailable verification are distinguished truthfully.
7. Security: no permission expansion, hidden access, unsafe path traversal or sensitive artifact publication.
8. Documentation: a new operator/developer/agent can understand installation, operation, architecture, testing and limitations from the repository alone.
9. Packaging: reproducible launch/install instructions are tested on macOS arm64; signing/notarization limitations are explicit.
10. Evidence: final report, screenshots, test output, performance notes, demonstration recording, traceability matrix and owner acceptance checklist are bound to the final `dev` SHA.

## Baseline performance measurements

No meaningful device-transfer baseline could be measured without an attached device. The no-device synthetic suite completed in 0.167 seconds. Final performance comparison must therefore distinguish synthetic measurements from physical-device acceptance measurements rather than inventing unsupported baselines.
