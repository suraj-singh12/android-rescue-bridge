# Android Rescue Local

Recover accessible files from an authorized Android phone to your Mac and share files or folders back to the phone. Review the selection and destination, then follow the transfer record to see what was saved and checked.

**[Download the latest release](https://github.com/suraj-singh12/android-rescue-bridge/releases/latest)** · [Install and launch](docs/INSTALLATION.md) · [Documentation index](docs/README.md)

![A completed transfer shows saved files and separate counts for checks on the Mac and comparisons with the phone.](docs/images/verified-transfer.webp)

*Released application with synthetic device data.*

## Choose a workspace

- **Quick Rescue** discovers matching categories and lets you choose which files to review.
- **Files** browses, searches and selects exact files or folders across shared storage.
- **Share** sends files and entire folders from this Mac to a verified phone after review. Reconnect the same phone to retry remaining items.
- **Transfers** shows incoming and outgoing results, verification receipts and errors. Reconnect and verify the same phone to resume an interrupted copy.
- **Tools → Install apps** installs new apps on a verified phone after review. See the [outbound guide](docs/OUTBOUND.md).
- **Terminal and Power** open Phone Shell in a drawer or full window. A separate Mac ADB tab handles supported local commands.
- **Tools** provides operations, rescue history and redacted diagnostics, plus entry points for advanced exports and optional screen control.

[Follow the operator guide](docs/USER_GUIDE.md) · [Explore advanced operations](docs/ADVANCED_OPERATIONS.md)

## What recovery covers

Local uses Android’s ordinary ADB permissions over USB or local Wi-Fi. Use it only with devices you own or are authorized to access. It cannot recover deleted files, bypass a screen lock or app sandbox, or create a complete phone clone.

Saved files are checked on the Mac using SHA-256. Phone-side comparison is limited to eligible files when Android supports it. Resume revalidates saved files and restarts incomplete files from the beginning. Independently open important recovered files before retiring the source phone. [Verification and recovery](docs/TRANSFER_INTEGRITY.md)

## Develop or automate

The portable distribution includes the [compatibility CLI](ANDROID_RESCUE_README.md). Run `./android-rescue.command --cli --help` from the extracted folder to see its options.

For source work, start with [Development](docs/DEVELOPMENT.md), [Architecture](ARCHITECTURE.md), and [Testing and evidence](docs/TESTING.md). Contributors and coding agents should also read [AGENTS.md](AGENTS.md).
