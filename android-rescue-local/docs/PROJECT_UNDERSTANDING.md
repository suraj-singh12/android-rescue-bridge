# Project understanding — Android Rescue Local

## Product purpose

Android Rescue Local is a macOS operator workbench for preserving data that ordinary, authorized ADB can read from an Android device. It is designed for urgent owner-authorized rescue where an operator needs a predictable interface, concurrent operations, transparent failures and resumable output rather than a collection of ad-hoc commands.

The product is not a forensic imager, root toolkit, lock bypass, full-phone clone or cloud/remote service. It uses Android's documented permission and authorization model. Android restrictions remain authoritative.

## Current product surfaces

| Surface | What it does |
| --- | --- |
| Loopback operator workspace | Guided connection, rescue operations, storage browsing/scanning/searching/fetching, operation control, independent PTY terminals, advanced operations, Rescue History, diagnostics and settings |
| Compatibility CLI | Preserves scripted Auto/Selective acquisition and existing case/resume behavior in `android_rescue.py` |
| Acquisition engine | Discovers readable roots, registers exact remote/local mappings, copies through ADB, verifies files, records retryable errors and writes reports |
| macOS packaging | Produces an unsigned app archive and a portable launcher archive with provenance and checksums |

## Trust and execution model

1. The operator runs the product locally on macOS and authorizes ADB on the Android device.
2. The workspace binds only to loopback and requires a random per-launch token. It is not a relay and does not expose ADB to the LAN or internet.
3. The connection manager verifies a selected device with an ordinary shell round trip and binds work to build fingerprint, hardware serial and model where available.
4. Substantial acquisitions run in isolated worker subprocesses. The operation manager bounds concurrency and exposes cancellation/retry state truthfully.
5. Reviewed copies use a private spool, verified destination staging and no-clobber publication. Compatibility CLI staging remains case-local. Exact remote-to-local evidence is retained in reports and SQLite state.
6. Android remains live. Source mutation cannot be eliminated with ordinary path-based pulls. Bounded source-side checksum comparison is a best-effort scoped verification layer, not proof that a source was frozen.

## Data boundaries

Case output may contain highly sensitive personal information. It is written under the operator-selected output directory, defaulting to `~/AndroidRescue`, and is never test fixture material. Logs and exported diagnostics are redacted where practical, but operators remain responsible for protecting case output.

The repository must contain only source, synthetic tests and documentation. Do not commit actual case directories, phone serials, real path inventories, device dumps or downloaded personal content.

## Evidence classes

| Evidence class | Meaning |
| --- | --- |
| Unit/synthetic fixture | Exercises code without a device; says nothing about physical transport or OEM behavior |
| Stateful ADB simulation | Exercises the complete local application stack against a host-backed ordinary-ADB command simulation; not an emulator or hardware |
| Emulator evidence | Would exercise Android runtime behavior, but no emulator is currently available in the inspection environment |
| Physical-device evidence | Only evidence that can support transport, permission, authorization and hardware-throughput claims |

The owner reported successful physical copies on the corrected baseline. Automated evidence is synthetic. The remaining device checks and their evidence are tracked in issue #38. [Owner evidence](https://github.com/suraj-singh12/android-rescue-bridge/issues/38#issuecomment-7674623670)

## Reliability semantics

- Connection rows alone do not prove connectivity; shell verification is required.
- Multiple devices require explicit selection; reconnecting to a different identity is not silently accepted.
- Operations are independent: cancellation of one process group must not cancel unrelated jobs or terminals.
- Completed operations are not resurrected as interrupted after a clean shutdown; interrupted jobs are restored without fabricating success.
- Resume is file-level. Missing, modified, corrupt or unverified files are copied again; there is no byte-offset continuation.
- `source-verified`, `locally-verified`, `source-unavailable`, `source-changed` and `verification-failed` are distinct states and must not be collapsed into a generic “verified” claim.

## Scalability model

The system intentionally bounds shallow directory rows and scan rows shown to the browser, while scans may index a larger catalog incrementally. Storage metadata uses batched shell round trips where available and falls back per entry. Transfers group compatible files into bounded ADB invocations. Queue growth, peak memory, process cleanup, throughput and terminal responsiveness are measured synthetically in `PERFORMANCE.md`.

## Important limitations

- No physical-device validation has been performed in the inspection environment.
- Android permission boundaries prevent universal recovery of private app data, locked profiles, encrypted vaults, Private Space/Secure Folder and hardware-bound authentication state.
- scrcpy interaction can alter device state and is not write blocking.
- Case-insensitive host filesystems can mask some case-variant collision behavior; exact evidence is in path mappings.
- Provider exports are best effort and permission-dependent; they are not complete message/database extraction.
- Phone Shell uses a locally bundled xterm.js emulator with bounded PTY transport. [Terminal dependencies](TERMINAL_DEPENDENCIES.md)

## Key documents

Read next: `DEVELOPMENT.md`, then `../ARCHITECTURE.md`, then the topic index in `README.md`.
