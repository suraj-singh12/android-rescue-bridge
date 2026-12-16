# Transfer integrity, retry and recovery

Inbound recovery uses ordinary authorized `adb pull`. [Outbound writes](OUTBOUND.md) have separate verification and retry semantics. A live Android device is not an atomic snapshot; files can change or disappear while copying.

## Legacy CLI and advanced acquisition

- Copies are first written under a case-local `.staging` area and promoted into their collision-safe final path only after `adb pull` reports success and the staged file exists.
- Promotion uses same-filesystem replacement, so operators do not see a partially written temporary file as a completed result.
- Interrupted workers finalize case metadata as `interrupted`; partial staged data is not represented as rescued data.
- SQLite remains the durable resume index. A `done` row is trusted on resume only when the local file matches its saved size and SHA-256.
- Resume is file-level, not byte-offset resume. Changed, missing, corrupt or unverified files are copied again.
- Case resume is bound to device/build identity. A wrong-device resume is refused unless the operator explicitly uses the documented force option.
- Hash manifests are generated only after final metadata is written, avoiding self-invalidating verification reports.

### Operator states and progress

Operations expose queued, preparing, running, verifying, paused, interrupted, retrying/manual-retry, completed, failed and cancelled states where the scheduler can know them. Progress is parsed from real worker output as files completed/total and percent; the application must not invent byte progress or completion when ADB does not supply it. The live device can change during a pass, so reports distinguish copied, skipped, failed and pending rows.

### Retry behavior

The acquisition engine retries failed multi-file batches individually. Operators can retry eligible advanced process operations from Operations. SQLite verification skips previously saved files whose receipts still match, and permanent inaccessible-source errors remain visible for operator review.

## Limits

- Ordinary ADB pulls do not themselves cryptographically verify source bytes. Android Rescue therefore performs bounded best-effort source-side SHA-256 comparison through the authorized device shell when `sha256sum` is available, while retaining local SHA-256 verification for every recorded file. Source verification is scoped and does not prove a live source remained frozen outside the measured interval; see `SOURCE_VERIFICATION.md`.
- Android metadata, permissions and filesystem behavior vary. Unsupported metadata is reported as unavailable rather than fabricated.
- Byte-level rates and exact completion times are shown only when defensible; file counts are the primary truthful progress signal.

## Reviewed workspace transfers

Exact Storage and Scan selections and selected Quick Rescue catalog files use the reviewed transfer contract. Comprehensive advanced acquisition and the compatibility CLI retain the legacy acquisition path described above. Results and retries use the reviewed canonical entries and frozen destination even when the operator changes the draft or active case.

### Quick Rescue catalog

The catalog uses the streaming enumeration and batched readable-file and canonical-path checks from preflight. It stores names, canonical paths, size, modification time and coverage in memory without invoking source hashing. Incomplete size or modification time is recorded as a coverage gap.

Each catalog belongs to one verified connection generation and expires after 30 minutes of availability. Folder and page selection resolve to exact numeric entry IDs in that catalog. Canonical paths deduplicate aliases, overlapping categories and folder selections. Selection revisions reject stale requests. The Select All switch changes the complete catalog for the active discovery. Folder and page controls retain their scoped selections. A new catalog, cancellation or generation retirement invalidates its selection and any pending catalog review. Navigation, sorting, searching the current list and Basic/Power changes read the stored catalog.

Selected-only review re-probes the chosen canonical regular files and rejects paths or known metadata that changed. Review admits files only when both size and modification time can be verified. The existing bounded phone hash check applies only to the reviewed selection. New entries require discovery and selection again. A partial catalog carries its coverage into review and requires explicit acknowledgement. The case is created and writing begins only after approval.

### Review and identity

Preflight uses a fresh D7.1 verified generation and the exact ADB transport ID. It limits enumeration to readable shared/external roots and the requested literal paths or categories. Alias and folder/child overlap is deduplicated by canonical file path. Scoped rows include the requested path, canonical source, root, known size or null, reviewed modification time when available, and bounded source digest when available. Missing, unreadable, empty and unsafe entries remain in the exclusion list. The workspace runs preflight as a cancellable job. Enumeration streams NUL-safe records and filters regular files by category before requesting metadata. Candidate metadata and canonicalization are batched. Links are resolved and checked against the authorized root before admission. Android shells that lack tagged find output use separate regular-file and symlink passes.

Discovery, review and the worker read the same versioned NUL-framed protocol. A single Toybox `stat` normally provides the size and modification time on separate lines. Python validates both fields and retains the timestamp text with its fractional seconds and zone. An incomplete pair triggers one batched re-probe of the affected paths using independent size and time queries. Missing, malformed or conflicting evidence is unavailable. The worker requires matching reviewed metadata before and after each pull and checks the actual byte count.

The scanner has no overall time or entry cutoff. Individual probes and idle device commands have deadlines, and the in-memory review evidence has a 64 MiB accounting budget. An unavailable root, incomplete walk, failed probe or exhausted evidence budget is recorded as coverage loss, separately from known excluded entries. A cancelled job makes its accumulated counters visible and cannot be approved. An ended partial scan requires explicit acknowledgement of unknown coverage before approving its immutable file list.

One unaccepted review is current for the case-selection surface and for each Mac ADB tab. A new preflight, dismissal, destination setting change, expired token or retired generation invalidates confirmation. Review tokens expire after 30 minutes. Start copy or a positive inline Mac ADB response approves the exact list and destination on the already authorized phone. Incomplete coverage requires its own explicit acknowledgement. Same-generation duplicate starts return the first attempt ID. The server records the reviewed scope, case or exact local target and first attempt before enqueue. The scheduler and the worker independently guard admission. The worker rechecks stable identity, canonical regular source and reviewed metadata at copy boundaries. A changed or unavailable source is a scoped file failure. SHA-256 observations are bounded by the existing source verification budget and Android remains live.

### Journal, publication and recovery

The per-user application-support `transfers.sqlite3` database is authoritative for reviewed scope, file outcomes and attempt history. Existing journals acquire WAL mode and additive status indexes on first open. The worker reads reviewed rows in bounded pages. It is additive to existing `.state/rescue.sqlite3` cases. The application projects successful case files and evidence into the existing storage maps and reports. An existing case can be selected after fresh review when its stored identity is complete and matches the verified phone. For older cases with insufficient identity, choose a new case. Legacy targeted workspace operations require a fresh review because they did not persist the expanded list. Compatibility CLI flags and existing case schemas remain supported.

The worker pulls a single authorized file to a private spool. It checks metadata against the review, hashes the copied bytes, and compares phone hashes within the existing budget. It then stages those bytes on the destination filesystem, fsyncs and checks the stage, records the expected digest and stage inode, and publishes with a descriptor-relative no-clobber hard link. The final entry must match the recorded inode, size and digest before the receipt commits. An occupied case filename gets a collision-safe name. If a recorded case copy was changed, the worker retains the existing bytes and saves the verified repair under a collision-safe name. Any displaced bytes remain outside that file's current receipt. Exact Mac ADB pulls require the same flat filename and refuse a collision, including an occupied name during recovery. A filesystem without safe hard-link publication returns a clear failure. Symlinked destination components are refused and directory identities are checked during publication.

The scheduler interrupts the affected process group on transport retirement. Reconnect verifies the phone and allows an explicit **Resume copy**. **Unpause process** resumes an already paused process and creates no attempt. Recovery verifies every claimed saved file locally by size and SHA-256, and compares the bounded phone observation when available. Missing or invalid case copies restart at byte zero. No queue entry is replayed on restart. The journal reconciles recorded publication intents against the destination inode and bytes. A verified linked file can acquire its receipt after a crash. Unlinked owned stages are discarded. An abandoned spool or hidden stage without an attributable publication record is never counted as saved. Legacy reports project case data and the Transfers view retains the precise scoped disposition and exclusions.

If a previous approval contains invalid or unavailable source metadata, resume requires a fresh review and approval. The original scope, attempts and saved files remain available in transfer history. For a new exact Mac ADB copy, choose another destination directory so the previous job keeps its reservation.

### Reviewed transfer API

All routes use the existing loopback token, Host and Origin checks. IDs are opaque. Send the current verified `generation` from `GET /api/state` for device-bound requests. A generation mismatch or failed identity gate returns HTTP 409. Validation and collision refusals return HTTP 400.

| Route | Request and result |
| --- | --- |
| `POST /api/catalog/start` | `{generation, categories}` starts asynchronous discovery. Returns HTTP 202 and `{id, generation}`. |
| `GET /api/catalog` | `id`, `generation`, `folder`, `query`, `sort`, `section`, `offset`. Returns progress or up to 50 rows with matching-folder and unique-selection totals, coverage and revision. Sections include browse, selected, coverage and exclusions. |
| `POST /api/catalog/select` | `{id, generation, revision, checked}` plus one of `file`, `files` (up to 50 IDs), or `folder` (`/` means all catalog matches). Returns the next selection revision. |
| `POST /api/catalog/cancel` | `{id, generation}` stops and retires that catalog, including any pending catalog review. |
| `POST /api/transfers/review` | `{generation, paths: string[]}` or `{generation, categories: string[]}`. An optional absolute or `~/` `destination` selects a new case under that folder for this review only. Returns `{review, generation, scope, files}` with the exact recoverable list, source phone, destination, known bytes, unknown-size count, partial flag and exclusions. |
| `POST /api/preflight/start` | Accepts the same case scope as synchronous review, or `{generation, catalog: {id, revision}, destination?}` for selected-only review. Returns HTTP 202 and `{id, generation}`. |
| `GET /api/preflight?id=…&generation=…` | Returns actual progress while running, cancelling or cancelled and detail on failure. A ready response includes review metadata, totals and initial pages. Add `section=files\|exclusions\|coverage&offset=…` to read subsequent 50-row pages. |
| `POST /api/transfers/invalidate` | `{review, generation, tab?}`. Cancels the matching scanner or discards the matching unaccepted review. |
| `POST /api/transfers/start` | `{review, generation, accept_partial?, tab?}`. Partial reviews require `accept_partial: true`. The historical `acknowledged` field is accepted as a deprecated, ignored compatibility field. Returns `{id, operation, attempt}`. A matching duplicate returns the initial operation without enqueueing another. |
| `GET /api/transfers` | Recent transfer summaries. `?compact=1` limits routine history payloads. `?id=<id>&compact=1` returns attempt totals and verification counts. Page `files`, `saved`, `pending`, `failed`, `exclusions`, or `coverage` using `section` and `offset`. Use `section=attempt&attempt=<number>` for recorded historical file outcomes. The full-detail response stays available for the local acceptance client. |
| `POST /api/transfers/resume` | `{id, generation, tab?}`. Rechecks the same stable phone and local destination and starts a new durable attempt. Mac ADB recovery requires a new or current ready Mac tab on that phone. |
| `POST /api/transfers/reveal` | `{id, seq}` reveals a registered saved file with its recorded inode. `{id}` opens the registered case folder when the transfer has saved files. |
| `POST /api/mac-adb/new` | `{generation, authorized: true}`. Returns a generation-bound tab. |
| `POST /api/mac-adb/command` | `{tab, generation, command, request?}`. Literal `help`, `exit`, or `pull "absolute phone file" "absolute Mac directory/"` (also `~/` directories). The workspace sends a request ID to get an inline approval token. Older clients can still request a legacy exact-pull review. |
| `POST /api/mac-adb/confirm` | `{tab, generation, review, response}`. A valid inline token accepts `y` or `yes` once. A blank, `n`, or `no` cancels. Other answers leave the token pending. |
| `POST /api/mac-adb/interrupt` | `{tab, generation, request?}`. The optional request ID targets the tab’s preflight, pending approval or associated copy. An interrupt without a request ID targets that tab’s active copy. |
| `POST /api/mac-adb/close` | `{tab, generation}` retires the tab, cancels pending approval and stops its active job. |

The durable transfer states are `queued`, `preparing`, `copying`, `checking`, `interrupted`, `cancelled`, `partial`, `failed` and `complete`. Each attempt exposes `copied`, `reused`, `failed` and `pending` counts. Current `unique_saved` counts each canonical source with a committed receipt once. This count is distinct from attempt totals and recorded exclusions. File outcomes carry local integrity and a separate comparison status such as `source-verified`, `source-unavailable`, `source-changed`, `locally-verified` or `verification-failed`. A limited or unavailable comparison cannot be interpreted as a successful comparison. Earlier outcomes and their receipts remain visible after failure or retry.

Mac ADB supports the fixed commands above. The application chooses the executable, ADB arguments, work directory, environment and verified device. Each tab submits at most one active exact-file transfer. Output uses the same scheduler, journal and verification as case copies. Normal macOS permissions apply.
