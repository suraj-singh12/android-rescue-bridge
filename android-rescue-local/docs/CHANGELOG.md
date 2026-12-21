# Changelog

## Unreleased

- Replaced the Send to phone dialog with the **Share** workspace beside Files: selection list with folder contents, phone folder browsing, review with names already in use, live progress, results and retry on one page. Install apps is unchanged.

- Completed Send to phone folder selection with a pick list, stopped writes on a verified disconnection and added same-phone retry of unconfirmed items. Added a dismissible result banner, a close control on every Terminal tab and consistent dialog sizing. See the [acceptance record](ACCEPTANCE_69.md).

- Added reviewed Send to phone and new-only standalone and split APK installation in the workspace and Mac ADB. Results appear in Activity.

- Added reviewed advanced acquisition, structured Activity results, local case verification and transport-specific Wi-Fi guidance. Removed repeated ownership declarations.

## 3.0.0

- R3.1 provides Basic rescue, Files, Transfers and the persistent Power terminal with offline xterm.js.
- Quick Rescue discovers matching categories asynchronously, supports a catalog-wide Select All switch and reviews only selected files.
- Files and Quick Rescue put Select All beside Review selection and show selected items in the current window.
- Ordinary reviewed copies start directly after review. Partial scans still require coverage acknowledgement. Inline Mac ADB copies require an affirmative response.
- Verified Android metadata retains size, nanosecond timestamps and timezone through review and copy.
- Copy receipts record local SHA-256 and bounded phone comparison. Explicit same-phone recovery verifies existing files before reuse.
- The unsigned macOS app and portable archives include checksums, source provenance and bundled terminal licenses.

## Development history before product versioning

- Added centralized verified connection management and guided USB/wireless connection.
- Added concurrent operation scheduling, cancellation/pause/resume/retry and independent persistent terminals.
- Replaced the defective Tk shell with a loopback token-protected browser workspace.
- Added storage browsing, recursive scan/search, filtering/sorting and targeted concurrent fetch.
- Hardened transfer staging, atomic promotion, truthful progress and verified file-level resume.
- Added operation-aware Rescue History, advanced-operation disclosures and redacted diagnostics.
- Added unsigned local macOS app-bundle build tooling and consolidated operator documentation.
- Closure hardening added stateful full-stack validation, implementation-audit regression fixes, bounded source-side checksum verification and quantitative synthetic performance validation.
- Documentation closure added repository/project onboarding, contributor development guidance, comprehensive operator/testing guidance and documentation audit evidence.
