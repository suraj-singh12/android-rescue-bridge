# Transfer integrity, retry and recovery

Android Rescue Local uses ordinary authorized `adb pull` operations only. A live Android device is not an atomic snapshot; files can change or disappear while copying.

## Integrity model

- Copies are first written under a case-local `.staging` area and promoted into their collision-safe final path only after `adb pull` reports success and the staged file exists.
- Promotion uses same-filesystem replacement, so operators do not see a partially written temporary file as a completed result.
- Interrupted workers finalize case metadata as `interrupted`; partial staged data is not represented as rescued data.
- SQLite remains the durable resume index. A `done` row is trusted on resume only when the local file matches its saved size and SHA-256.
- Resume is file-level, not byte-offset resume. Changed, missing, corrupt or unverified files are copied again.
- Case resume is bound to device/build identity. A wrong-device resume is refused unless the operator explicitly uses the documented force option.
- Hash manifests are generated only after final metadata is written, avoiding self-invalidating verification reports.

## Operator states and progress

Operations expose queued, preparing, running, verifying, paused, interrupted, retrying/manual-retry, completed, failed and cancelled states where the scheduler can know them. Progress is parsed from real worker output as files completed/total and percent; the application must not invent byte progress or completion when ADB does not supply it. The live device can change during a pass, so reports distinguish copied, skipped, failed and pending rows.

## Retry behavior

The acquisition engine already retries failed multi-file batches individually. Operators can retry a selected terminal operation or all failed/interrupted/cancelled process operations from Operation Centre. A retry starts the operation again but SQLite verification prevents repeating files already verified as done. Targeted-fetch path manifests are retained in operation state so queued or retried fetches do not lose their selections. Permanent inaccessible-source errors are not infinitely retried automatically; the operator is shown the failure reason and decides whether to retry after correcting the cause.

## Limits

- Ordinary ADB pulls do not themselves cryptographically verify source bytes. Android Rescue therefore performs bounded best-effort source-side SHA-256 comparison through the authorized device shell when `sha256sum` is available, while retaining local SHA-256 verification for every recorded file. Source verification is scoped and does not prove a live source remained frozen outside the measured interval; see `SOURCE_VERIFICATION.md`.
- Android metadata, permissions and filesystem behavior vary. Unsupported metadata is reported as unavailable rather than fabricated.
- Byte-level rates and exact completion times are shown only when defensible; file counts are the primary truthful progress signal.
