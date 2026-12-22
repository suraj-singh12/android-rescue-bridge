# Android Rescue Local architecture

## Purpose and boundaries

Android Rescue Local preserves data that ordinary, authorized ADB can read from an Android device into an organized macOS case directory. It orchestrates documented ADB behavior; it is not a remote relay, Android service, rooting system, lock bypass, deleted-file recovery tool, forensic imager or full-device restore product.

USB and already reachable wireless ADB endpoints use the same serial-scoped interface. `--pair` and `--connect` invoke Android's normal wireless pairing/connection commands. Compatibility with a separately established Rescue Bridge endpoint is preserved in principle, but that composition is outside current validated scope.

## Component map

| Component | Responsibility |
| --- | --- |
| `android-rescue.command` | Locate the adjacent project, add common Homebrew paths and launch the workspace or forward CLI arguments |
| `android_rescue.py` | Standard-library compatibility CLI and acquisition engine (reported engine version remains `2.1.1` for CLI compatibility) |
| `rescue_app/connection.py` | Explicit connection state, device verification, identity binding, bounded reconnection and redacted diagnostics |
| `rescue_app/operations.py` | Bounded concurrent operation scheduler, cancellation/pause support, process-group supervision, output backpressure and operation journal |
| `rescue_app/terminal.py` | Independent PTY-backed shells with scrollback, command history/search support, Ctrl-C isolation, resizing and safe host rendering |
| `rescue_app/backend.py` / `rescue_app/worker.py` | Case preparation/finalization and isolated worker subprocesses that reuse the acquisition engine |
| `rescue_app/transfer_api.py`, `transfers.py`, `transfer_worker.py` | Reviewed scope, durable attempts/receipts and no-clobber publication on the existing scheduler |
| `rescue_app/outbound.py`, `apk.py`, `outbound_worker.py` | [Reviewed writes](docs/OUTBOUND.md) from Share, Tools and Mac ADB. Both interfaces submit the same scope via the existing scheduler and Activity result contract. |
| `rescue_app/storage.py` / `catalog.py` | ADB browsing, streaming discovery and shared reviewed metadata. The catalog owns generation-bound rows, selected IDs and selection revision. |
| `rescue_app/webapp.py` / `rescue_app/web_ui.py` / `rescue_app/ui/` | Loopback API and locally bundled Basic and Power workspace |
| `Adb` | Serial-scoped subprocess commands, directory probes, delimited scans, batched metadata, pulls and transfer timeout wrappers |
| `StateDB` | SQLite WAL state for storage files, app artifacts, integrity and verification metadata |
| Discovery/selection/acquisition functions | Find readable roots, index paths, register exact destinations, copy files/APKs/app archives/providers/metadata/diagnostics |
| Report functions | Local SHA-256 manifests, path mappings, failures, source-verification reports and human-readable summaries |
| `scripts/release.py` | Immutable-source distribution build, verified extraction, version and asset checks |

The browser calls the loopback routes in `webapp.py`. Those routes delegate to connection, storage, transfers, operations and terminals. Transfer admission owns review tokens and immutable scope. The transfer worker owns copy transitions and receipts. `transfers.py` owns the journal and descriptor-relative destination primitives. Workers and storage reuse `Adb`, `StateDB` and reports through `backend.load_engine`.

Python uses only the standard library. External executables are `adb` and optional `scrcpy`. Phone Shell uses an official pinned [xterm.js bundle](docs/TERMINAL_DEPENDENCIES.md) embedded in the loopback page.

## Operator workspace trust model

The initial Tkinter shell was abandoned after deviceless macOS inspection showed Tk text content failing to render even in a minimal reproduction. The replacement is a standard-library loopback web application: Python owns state and privileged subprocess work; the browser is only a rendering/control surface.

The server binds to `127.0.0.1`, uses a random per-launch token, validates loopback Host/Origin values and does not expose ADB to the network. It is not a relay. Closing a browser tab does not inherently stop worker processes; authoritative lifecycle state is in the operation manager.

### Basic and Power workspace

The R3.1 Basic workspace presents Rescue, Files, Share and Transfers. Share (`ui/share.js`) is a page over the existing outbound review, scheduler and worker. It adds a metadata-only inspection route for the selection list and holds no transfer logic. Power and the Basic drawer mount the same Terminal. The browser keeps per-identity drafts and one persistent emulator per attached Phone Shell. Independent bounded update paths handle terminal output, connection snapshots, scan progress, transfer summaries and visible file pages. A layout change does not call an operation, resume or session endpoint. Rendered connection, session, transfer and verification state comes from the existing services. Phone Shell uses the generation-bound PTY. Mac ADB submits the restricted reviewed-transfer request. The Files browser binds folder reads and scoped search to the requested generation. See [the operator guide](docs/USER_GUIDE.md).

## Connection and identity flow

1. Discover `adb devices -l` rows without treating a row alone as connectivity.
2. Require explicit selection when multiple devices are present.
3. Verify the selected ADB transport with a bounded ordinary shell round trip.
4. Require stable hardware serial, build fingerprint and model before issuing a verified connection generation.
5. Bind case resume and worker start to that identity. A mismatch refuses to bind new work rather than silently transferring responsibility to another device.
6. The single connection monitor verifies same-phone return and retires the old generation. Users explicitly start a fresh shell or retry interrupted work. See [connection and API details](docs/CONNECTION.md) and [interactive terminal lifecycle](docs/OPERATIONS_TERMINAL.md).

## Operation execution model

Substantial acquisitions run in isolated worker subprocesses. The scheduler bounds concurrent workers, tracks queued/running/completed/failed/cancelled states, captures bounded output and writes a crash-safe journal. Cancellation targets the selected process group only. Completed operations are not restored as interrupted after clean shutdown; genuinely interrupted operations remain truthful and retryable.

Reviewed workspace copies persist a canonical expanded list and the accepted device/destination before queueing. A separate per-user SQLite journal owns reviewed outcomes and attempts. Explicit same-phone recovery rechecks individual receipts and never re-expands the draft. [Transfer contracts and API](docs/TRANSFER_INTEGRITY.md).

Independent terminals are separate PTY processes rather than operation workers. Ctrl-C affects only the foreground command in that shell.

## Storage browsing and scanning

Shallow browsing resolves canonical storage aliases, prevents parent navigation outside the storage root and returns bounded browser rows. Metadata collection uses one shell round trip for batches of up to 100 paths when supported, falling back to per-entry metadata without losing kind/size/modified fields. Names are carried positionally or with control delimiters so whitespace/control characters are not corrupted.

Recursive discovery streams file and link names, filters regular files before metadata probes and verifies candidate paths in batches. Quick Rescue retains one bounded, generation-bound category catalog in memory. Its sorted canonical paths support folder ranges, unique counts and size totals, selection revisions and 50-row pages. The catalog-wide Select all switch operates on this in-memory selection. Discovery, reviewed preflight, worker verification and resume share the NUL-framed Android metadata protocol, retaining fractional seconds and timezone. The browser can browse the catalog while other operations run. Preflight uses only the selected catalog entries and checks their paths and metadata before applying the existing hash budget. Exact Files selections use the existing path preflight, including explicit folder scopes. A device command with no output can time out. Flowing enumeration continues until it finishes, is cancelled, loses the generation or reaches the evidence budget. [Catalog and review contracts](docs/TRANSFER_INTEGRITY.md#quick-rescue-catalog)

## Copy, staging and resume mechanism

`storage_files` is keyed by storage-root label and remote path. `app_artifacts` is keyed by kind, package and remote path. Rows record local destination, pending/done/error, error text and update time. Additive `file_integrity` records local size, SHA-256, verification status/details and optional bounded remote digest without replacing existing tables.

Legacy CLI and advanced storage transfers group paths by local parent and copy up to 32 files per ADB invocation. Failed batches retry individually. Collision-renamed basenames use exact destination pulls. SQLite's case-insensitive destination lookup handles common filename case collisions by adding a stable source-path-derived suffix; exact evidence remains in remote-to-local mappings.

Legacy CLI and advanced acquisition use a `.staging` area and atomic promotion into final case paths. Reviewed copies use a private spool and destination-filesystem staging with no-clobber publication. On resume, done rows are skipped only when the local file matches its saved size and SHA-256. Missing, modified, corrupt or legacy unverified files are recopied. Resume is file-level, not byte-offset continuation and not synchronization of a mirror.

## Source and local verification

Every recorded copied file receives local size/SHA-256 integrity state. In addition, when the device shell supports `sha256sum`, Android Rescue performs bounded best-effort source-side SHA-256 comparison before and after in-scope copies. Defaults are capped by file count and bytes; larger sets fall back to local verification.

Statuses are deliberately distinct: `source-verified`, `locally-verified`, `source-unavailable`, `source-changed` and `verification-failed`. A checksum-mismatched copy is not marked done; it remains retryable. See `docs/SOURCE_VERIFICATION.md` for exact semantics and overhead. This is not immutable forensic acquisition and does not prove a live source remained unchanged outside the measurement interval.

When usable `find -print0` is unavailable, broad acquisition can fall back to recursive ADB pull. That fallback lacks per-file indexing and is explicitly reported as completeness-unverified.

## Other acquisition paths

- APKs: query package paths and preserve base/split installers. These are not app account/session data.
- Private data: use `run-as` only where Android permits it, normally debuggable apps. Archives use `.partial` staging, full member/payload reads and completion receipts.
- Providers: best-effort call log, SMS, MMS, contacts and calendar queries; permissions vary and denials are explicit.
- Bugreport: optional large sensitive Android diagnostic export.
- scrcpy: independent interactive screen control for legitimate unlock/export workflows. It can change device state and is not write blocking.

## Output and failure interpretation

Default output base is `~/AndroidRescue`. Cases contain `storage/`, `apps/`, `providers/`, `metadata/`, `bugreport/`, `manifests/`, `reports/`, `logs/` and `.state/rescue.sqlite3` as applicable.

Final manifests are generated after acquisition metadata is finalized; interrupted/failed sessions remove stale manifests. Reports include SQLite file errors and current-run operation errors for incomplete scans and failed exports. Open items produce a non-clean completion state. Completion means the requested ordinary-ADB workflow reached its recorded end state; it does not mean physical imaging, universal recovery or complete application state transfer.

Android sandboxing, locked profiles, encrypted vaults and hardware-bound keys remain effective. Keep the source device until critical recovered files are opened and checked independently.

## Persistence and privacy

Case state uses SQLite WAL so interruption does not depend on a final in-memory flush. Workspace operation journals are local JSON state. Diagnostics redact device serials and sensitive values where practical, but operators remain responsible for protecting case output. Real personal case data must not enter source control or synthetic test fixtures.

## Performance architecture

Scalability depends on bounded browser rows, incremental scan streaming, batched shell metadata, grouped ADB pulls, worker concurrency limits and bounded output capture. Quantitative stateful-simulator measurements and known limits are maintained in `docs/PERFORMANCE.md`; physical throughput requires device evidence.

## Current validation summary

Branch qualification uses macOS and Linux CI, stateful ADB, native shell metadata probes, Chromium workflow regression and extracted distribution startup. The owner reported successful physical copying on the #49-corrected baseline. The remaining hardware checks are recorded separately. [Testing guide](docs/TESTING.md) · [Owner evidence](https://github.com/suraj-singh12/android-rescue-bridge/issues/38#issuecomment-7674623670)

## Reviewed advanced work

The loopback routes delegate inventory, selection, review and start to rescue_app/advanced.py. The server retains bounded, expiring reviews, pins the parent directory identity and issues a unique case path. The scheduler checks the generation before process launch. The worker verifies transport identity again before creating output. Advanced results are written atomically under Application Support and copied to completed collection cases. Activity reads these records separately from bounded console output. Local verification reads recorded baselines without entering acquisition finalization. See [advanced operations](docs/ADVANCED_OPERATIONS.md).
