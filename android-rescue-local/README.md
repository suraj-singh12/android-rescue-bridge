# Android Rescue Local

Rescue accessible Android data to your Mac over USB or local Wi-Fi. Prioritize important files, resume interrupted sessions, and keep a clear record of what was copied and what failed.

## Capabilities

- **Automatic or selective collection:** photos, videos, audio, documents, downloads and other ADB-readable shared or removable storage.
- **Manual storage browser:** choose individual files or entire folders.
- **Verified resume:** check saved local file sizes and SHA-256 hashes before skipping completed storage files and APKs.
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

The workspace opens in the browser on loopback with a per-launch token. Use **Connection** to select a verified device, then work through **Rescue**, **Storage**, **Scan & Search**, **Operations**, **Terminal**, **Rescue History**, **Advanced** and **Diagnostics**.

The compatibility CLI remains available:

```bash
./android-rescue.command --cli --help
python3 android_rescue.py --mode selective --scrcpy
```

Cases are saved under `~/AndroidRescue` by default. Continue an interrupted case from Rescue History or with:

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

Resume operates at file level. Local integrity checks do not verify source-side hashes or detect later changes on the phone. Collection happens on a live device; independently open and verify important recovered files before retiring the source phone. Operator actions through scrcpy can change phone data.

## Documentation and validation

- [Documentation index](docs/README.md) — reading order for installation, use, security and subsystems.
- [Operator guide](docs/USER_GUIDE.md) — workspace workflow.
- [Installation](docs/INSTALLATION.md) — requirements and unsigned app bundle.
- [Security](docs/SECURITY.md) — authorization and privacy boundaries.
- [Legacy CLI operator guide](ANDROID_RESCUE_README.md) — detailed CLI workflows.
- [Architecture](ARCHITECTURE.md) — implementation, state and integrity handling.
- [Contributor guidance](docs/CONTRIBUTING.md) — development expectations.
- [Android Rescue Remote](../android-rescue-remote/README.md) — the separate tool for connections across networks.

Run the synthetic regression suite from this directory:

```bash
python3 -B -m unittest discover -s tests -v
```

**Status:** the dev candidate has synthetic regression coverage and packaging checks. No physical-device acceptance is claimed unless separately evidenced.
