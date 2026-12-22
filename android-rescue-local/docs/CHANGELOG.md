# Changelog

## Unreleased

## 3.1.0

- **Share** sends selected files and entire folders from your Mac to an authorized phone. Browse the destination, review names and conflicts, follow progress while using the workspace, and check the results. Existing phone files are never overwritten.
- Interrupted sends retain confirmed items and support a fresh review of the remaining items after the same verified phone reconnects. Each remaining file restarts from the beginning. Size-only verification is identified when a phone digest is unavailable.
- **Install apps** installs new standalone APKs and explicitly selected split APK sets. The review identifies packages and versions, and results report Android's response and installation verification. Updates and replacement remain unsupported.
- Mac ADB supports reviewed push, install and install-multiple operations through the same services as Share and Install apps.
- Advanced acquisition provides app installer exports, permitted app data and Android exports, device information, bug reports, case verification, comprehensive acquisition and optional screen control, with structured Activity results.
- Improved local Wi-Fi pairing and connection guidance, transport grouping, rescue history, diagnostics and settings. Removed redundant ownership declarations while preserving Android authorization and operation review.
- Refined dialog spacing, compact navigation, responsive file lists, dismissible result banners and individual Terminal tab close confirmations. Fixed the race when retrying a send immediately after reconnecting.
- Fixed a loopback startup race by binding directly to a kernel-assigned port. Extracted launcher checks retain redacted startup diagnostics on failure.

Existing case records and the compatibility CLI's independent version are retained. The macOS app and portable archive remain unsigned and unnotarized; Python and Android platform-tools are required. See [Installation](INSTALLATION.md), [Send and install](OUTBOUND.md) and the [acceptance record](ACCEPTANCE_69.md) for scope and limitations.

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
