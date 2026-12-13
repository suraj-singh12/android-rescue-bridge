# Android Rescue Local

Rescue accessible Android data to your Mac over USB or local Wi-Fi. Prioritize important files, resume interrupted sessions, and keep a clear record of what was copied and what failed.

## Capabilities

- **Automatic or selective collection:** photos, videos, audio, documents, downloads and other ADB-readable shared or removable storage.
- **Manual storage browser:** choose individual files or entire folders.
- **Verified resume:** check saved local file sizes and SHA-256 hashes before skipping completed storage files and APKs, with bounded source-side comparison where Android shell support is available.
- **App and device exports:** preserve APKs, device inventories and diagnostics; attempt contacts, messages and private app data only where Android permits access.
- **Traceable results:** structured case folders, checksum manifests, source-to-destination mappings and failure reports.
- **Optional screen control:** launch scrcpy alongside collection for authorized interaction and app exports.

## Quick start

Requires macOS, Python 3.9+ and ADB. Install ADB and optional scrcpy with Homebrew:

```bash
brew install --cask android-platform-tools
brew install scrcpy   # optional
```

Enable USB debugging, connect the phone and approve Android's authorization prompt. Launch the operator workspace:

```bash
./android-rescue.command
```

The workspace opens on loopback with a per-launch token. Verify the phone in **Rescue**, then use **Quick Rescue** for category discovery or **Files** for exact paths. **Transfers** shows reviewed copies and receipts. **Terminal** opens the drawer, and **Power** gives the same sessions a full window. **Tools** contains Operations, Rescue History, advanced acquisition and diagnostics.

The compatibility CLI remains available:

```bash
./android-rescue.command --cli --help
python3 android_rescue.py --mode selective --scrcpy
```

Cases are saved under `~/AndroidRescue` by default. Resume a reviewed copy in **Transfers** after the same phone is verified. Resume a compatibility CLI case with:

```bash
python3 android_rescue.py --resume ~/AndroidRescue/YOUR_CASE_DIRECTORY
```

An optional unsigned convenience app bundle can be built locally:

```bash
./scripts/build_macos_app.sh
```

See [installation](docs/INSTALLATION.md) for exact requirements and unsigned-bundle limitations.

## Scope and limitations

Use only with devices you own or are explicitly authorized to access. Android's normal ADB permissions remain in force: this tool does not bypass locks, encrypted vaults or app sandboxing, recover deleted files, or create a complete phone clone.

Resume operates at file level; there is no byte-offset continuation. Local integrity checks validate the saved copy, while bounded source-side checksum comparison is performed only for in-scope files where ordinary shell `sha256sum` is available. Collection happens on a live device, so no result proves the source remained frozen. Independently open and verify important recovered files before retiring the source phone. Operator actions through scrcpy can change phone data.

## Documentation and validation

- [Documentation index](docs/README.md) — reading order for installation, use, security and subsystems.
- [Operator guide](docs/USER_GUIDE.md) — workspace workflow.
- [Installation](docs/INSTALLATION.md) — requirements and unsigned app bundle.
- [Security](docs/SECURITY.md) — authorization and privacy boundaries.
- [Legacy CLI operator guide](ANDROID_RESCUE_README.md) — detailed CLI workflows.
- [Architecture](ARCHITECTURE.md) — implementation, state and integrity handling.
- [Project understanding](docs/PROJECT_UNDERSTANDING.md) — product model, trust boundaries and evidence classes.
- [Contributor development guide](docs/DEVELOPMENT.md) — setup, test harnesses and debugging.
- [Testing guide](docs/TESTING.md) — validation commands, evidence labels and physical-device checklist.
- [Contributor rules](docs/CONTRIBUTING.md) — repository workflow expectations.
- [Release policy](docs/RELEASING.md) — versioning, qualification, artifacts, and owner authorization.
- [Android Rescue Remote](../android-rescue-remote/README.md) — the separate tool for connections across networks.

Run the synthetic regression suite from this directory:

```bash
python3 -B -m unittest discover -s tests -v
```

See the testing guide for current qualification commands and the remaining owner checks. [Testing and evidence](docs/TESTING.md)
