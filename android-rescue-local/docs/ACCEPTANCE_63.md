# Local functional acceptance

[Issue #63](https://github.com/suraj-singh12/android-rescue-bridge/issues/63) · [Walkthrough](ADVANCED_OPERATIONS.md) · [Qualification commands](TESTING.md)

The PR identifies the exact candidate and CI run. The audit started from dev e6bdb4fe5c8433424b5cc57817fdd29e86a46ee3. The published v3.0.0 tag points to e83bd3d15c28876ac147f660d211c7975076b980. The owner previously accepted core recovery and later reported working Wi-Fi. The original wireless fault and physical exit-code causes remain unresolved.

## Owner follow-up

The owner authorized the corrective PR into dev and a separate promotion to main after qualification. This authorization covers the dialog corrections and existing #63 work. Physical checks below remain distinct. The [PR acceptance record](https://github.com/suraj-singh12/android-rescue-bridge/pull/64) identifies the final SHA and CI links.

Tools uses a compact 450 px menu. Forms and information use up to 560 px. Inventories, detailed results and technical reports can use 760 px. Header navigation restores the parent panel, retained draft, scroll position and focus. The browser regression checks desktop and compact sizes, including an open Terminal drawer and a repeat review with the original app selection.

[Corrected Tools](images/issue63-tools.png) · [Compact advanced menu](images/issue63-compact.png) · [Updated results](images/issue63-results.png)

## Original synthetic screenshots

[App selection](images/issue63-app-selection.png) · [Provider results](images/issue63-provider-results.png) · [Verification](images/issue63-verification.png) · [Activity](images/issue63-activity.png)

## Findings and acceptance matrix

Browser evidence uses Chromium, a disposable home, the real loopback API, scheduler and workers, with synthetic ADB and host files. Unit evidence isolates parser and lifecycle behavior. The final column identifies remaining physical checks or limitations.

| Destination and controls | Baseline classification and trace | Resolution and controlled evidence | Owner check |
|---|---|---|---|
| Rescue, USB, choose phone, refresh, reconnect | Working. Discovery, explicit connect and shell probe issue a generation. | Connection tests exercise unauthorized, replacement, stale input and recovery. | Approve USB and reconnect. |
| Wi-Fi setup, pair, already paired, discovery, connect | Incomplete. Pairing hid the ADB failure and entering setup retired the binding. | Pair via stdin, validate local address, explain handshake, timeout and permission failures, verify the connection and group matching transports. Unit tests cover failure, success and identity. | Use real ports, check Local Network prompts, switch explicitly. |
| Quick Rescue, categories, discovery, cancel, folder/page/all selection, filtering, review, destination, partial acknowledgement, Start copy | Working. Catalog IDs and revisions feed reviewed preflight and durable transfer admission. | Core browser and stateful suites check exact selection, bytes and receipts including the 23,131,228-byte fixture. | Open a small recovered selection. |
| Files, back/up, breadcrumbs, path, search, cancel, export, range and cross-folder selection | Working. Folder and scan APIs bind to the selected generation. | Existing workspace, catalog, stateful and browser regressions cover browsing, metadata and selection. | Check a nested folder and exported search. |
| Transfers, status, cancel, resume, report, filters, reveal | Working. Transfer journal records attempts and receipts. | Existing stateful checks cover interruption, wrong phone, changed local bytes and collision-safe recovery. | Reveal an actual saved file. |
| Basic, Power, drawer, resize, Phone Shell, Mac ADB, tabs, history, search, clear, transcript, interrupt, close | Working with redundant declaration. Terminal routes guard PTY input, Mac commands use inline approval. | Removed ownership wording and tab attestation validation. Desktop regression verifies native shell continuity, cancel and confirmed pull. Terminal tests cover session isolation. | Check keyboard and clipboard in the Mac browser. |
| Advanced review, edit, cancel, start | Defective. The old worker endpoint accepted generation −1 in the baseline fixture. | Inventory and start use single-use reviews. The browser test rejects unknown packages, destination overrides and starts after reconnection. | Verify the intended phone and new case path. |
| App installers, search, filter, select all and individual selection | Incomplete. Empty inventory previously completed with zero installers. | Package-specific worker validates ZIP and manifest, saves base and splits, reports errors per app. Browser compares both saved APKs byte for byte. | Check OEM APK paths and a denied split. |
| App data, access and selection | Android-limited. Only status.json existed in the empty baseline run. | Access probe disables restricted packages. Browser extracts files/note.txt and compares its contents. Unit tests reject truncated TAR. | Try a debuggable and a restricted app. |
| Android exports, five independent choices | Defective. Baseline wrote five empty text files. | Browser checks selected SMS bytes, empty MMS, unavailable calendar, denied call history and no contacts file. Partial status replaces generic exit 2. | Check OEM-specific responses. |
| Device information, save | Incomplete. Raw technical inventories lacked a summary. | Review readable properties and save a text report. Browser checks its model field and stored integrity. | Compare device settings. |
| Android bug report, collect, cancel and retry | Defective. Zero exit without an artifact appeared complete. | Browser reads the ZIP text member and retries after a missing-output failure. Activity exposes collection and cancel. | Cancel a live report and open a completed ZIP. |
| Verification report, select case, verify and download | Defective. Rehashing replaced evidence after a modification. | Read-only comparison against saved hashes. Browser detects a changed report offline and checks manifest bytes after verification. | Try an older case, then change a disposable copy. |
| Comprehensive scope | Incomplete. Storage and metadata ran implicitly. | Only reviewed categories reach the worker. Browser selects metadata plus a local manifest and checks absence of storage, apps, providers and bug reports. | Include shared storage on a small disposable phone. |
| Screen control, launch and stop | Optional executable. Spawn was treated as active. | Check availability, verify identity, wait for scrcpy texture initialization and supervise its process group. Browser fixture uses a synthetic helper and verifies Stop. | Test missing, active, ended and failed sessions with real scrcpy. |
| Activity, view results, technical details, retry, cancel | Incomplete. Internal labels, static state and raw exit codes. | Scheduler preserves outcomes, browser reads worker result records and retries into a fresh case. Existing concurrency tests check unrelated work. | Leave a shell active during collection. |
| Rescue History, choose case, reports, use case, Finder | Incomplete. No report inspection. | Registered case metadata and regular-file previews. Browser selects a saved case and inspects advanced results. | Check Finder and use the case for a reviewed copy. |
| Connection help, diagnostics and export | Incomplete. Discovery and refresh feedback were unclear. | Browser checks verification feedback and downloads an allowlisted summary. | Check macOS permission advice. |
| Settings, save, new case, disconnect | Defective. Unvalidated settings were persisted. | Validate paths and worker range, save atomically, invalidate affected reviews. Browser checks disk persistence and invalid limit refusal. | Relaunch and verify defaults. |
| Layout, keyboard, dialog closure | Incomplete. Inconsistent Tools controls and overflow. | Browser checks Tools and Advanced at 1280×800, 800×800 and 660×600, focus restoration and geometry. CI browser artifacts contain screenshots and advanced-results.json. | Check compact window with the drawer open. |

## Physical acceptance checklist

Use synthetic content on an authorized device. Record macOS, browser, Android, platform-tools and scrcpy versions. Keep private logs and identifiers local.

- [ ] Verify USB, pair on a fresh code, reconnect using the connection port and inspect both transports. Confirm disconnection retires the old shell and transfer.
- [ ] Run Quick Rescue and Files, inspect the report, interrupt and resume, check saved bytes and open the destination in Finder.
- [ ] Export one split app, check restricted and accessible app data, and select a single provider. Inspect actual files and denied or empty outcomes.
- [ ] Compare device information, cancel and retry a bug report, then check a small comprehensive selection for scope and progress.
- [ ] Disconnect the phone and check an unchanged and a modified case. Download the verification report and inspect original hashes.
- [ ] Exercise scrcpy startup, control, Stop, window close and unavailable guidance. Keep another operation and shell active.
- [ ] Inspect Activity and History, use a case, export diagnostics, relaunch after saving settings and check focus and scrolling at compact size.

Owner acceptance gates promotion. Send to phone and Install APKs are deferred to a separate milestone.
