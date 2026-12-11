# Storage browsing, scanning, search and targeted fetch

## Operator model

The workspace exposes three related but distinct storage operations:

1. **Browse** direct children of a readable directory. Rows include name, type, size when Android permits `stat`, and exact remote path. Navigating Up is constrained to the selected storage root.
Browsing includes explicit roots, breadcrumbs, parent/back/forward navigation, refresh, filtering and sorting. Date metadata is displayed when Android permits `stat`; unavailable metadata is labelled rather than invented.

2. **Scan** recursively enumerate files below a chosen root. Scanning is an operation-centre job, streams batches incrementally, reports time-to-first-result/duration where available, and can be cancelled without affecting terminals or unrelated operations.
3. **Search/select/fetch** filter the visible scan catalog locally, select one or many paths, and submit one targeted acquisition worker for the batch.

The scan browser intentionally caps rendered rows at 10,000. This is a display bound, not a claim about device completeness. Scan status always distinguishes complete, partial and interrupted scans. Hidden dot-files and `.nomedia` locations are included when Android's `find` can read them.

## Safety and correctness rules

- Browsed and fetched paths must be absolute Android paths. Targeted fetches are POSIX-normalized before comparing them with discovered storage roots; `..` segments cannot be used to escape the selected root.
- Storage roots come from the acquisition engine's canonical discovery rather than hard-coding only `/sdcard`.
- Multiple selected paths are fetched by one worker invocation so they share the same case and collision namespace.
- A scan is read-only enumeration. Fetch is the only operation that copies data.
- Permission or command failures are surfaced as partial/error state; they are not hidden as an empty folder or complete scan.

## Concurrency

Scoped search uses the operation scheduler, streams a name-filtered catalog and returns 100 rows per page. The displayed result count and explicit partial state include traversal or retention limits. Reviewed discovery has its own cancellable preflight job and continues independently of the current view. [Preflight and coverage](TRANSFER_INTEGRITY.md#review-and-identity) A terminal, screen-control session or storage browse can remain usable while scanning. Acquisition workers that write the same case are serialized to protect collision and report state; independent scan/read operations can continue.

## Known boundaries

- Directory metadata is gathered with ordinary Android shell commands. Where supported, metadata is batched (up to 100 paths per shell round trip) to avoid the earlier large-directory bottleneck; fallback remains per-entry. The browser row cap prevents unbounded UI work, while scans can index larger catalogs incrementally.
- Scan search indexes paths, not file contents.
- Symlink behavior is Android/ADB dependent. Canonical root discovery avoids common aliases but cannot make unreadable or protected data available.
- No physical-device performance claim is made without an authorized attached device.


## Large-directory metadata batching

Directory browsing uses batched kind/size/modified metadata requests (up to 100 paths per shell round trip) and falls back to per-entry metadata if a limited shell cannot complete the batch. The display remains bounded at 2,000 entries; partial or failed listings are surfaced rather than represented as complete.
