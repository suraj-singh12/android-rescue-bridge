# Installation and launch

## Requirements

- macOS 13 or newer. The bundle uses the host Python and ADB on Apple Silicon or Intel. See release provenance for the tested build architecture.
- Python 3.9 or newer on `PATH`. Use a supported Python version, such as 3.12 or 3.13.
- Android platform-tools providing `adb` on `PATH`; Homebrew install: `brew install --cask android-platform-tools`
- Optional `scrcpy` only for interactive screen control: `brew install scrcpy`
- An authorized Android device with USB debugging or wireless debugging enabled

No Python package installation is required for the operator workspace. It uses the Python standard library and ordinary local `adb` commands.

## Quick start

```bash
cd android-rescue-local
./android-rescue.command
```

The launcher opens a loopback-only browser workspace with a per-launch token. It is not an internet-facing service.

## Release archives

A release includes a macOS app ZIP and a portable ZIP with the same workspace and compatibility CLI. Compare the downloaded archive's `shasum -a 256` value to `SHA256SUMS.txt` from the release. Extract with Archive Utility or `ditto -x -k FILE.zip DESTINATION`. Open the app bundle or run `./android-rescue.command` from the portable folder. Both require Python and ADB. The app is unsigned and unnotarized, so macOS may require explicit Gatekeeper approval. [Release policy](RELEASING.md)

## Optional local app build

```bash
cd android-rescue-local
./scripts/build_macos_app.sh
```

The builder expects a new output path. Copy `dist/Android Rescue Local.app` to Applications if desired. This is an unsigned, unnotarized local convenience bundle. macOS Gatekeeper may require explicit approval; do not claim notarized installation. The bundle still requires `adb` on `PATH`.

## Compatibility CLI

```bash
./android-rescue.command --cli --help
```

## Credential and authorization requirements

The device owner must unlock the phone and authorize this Mac when Android prompts. Wireless pairing codes are entered by the operator and are not stored by the workspace.
