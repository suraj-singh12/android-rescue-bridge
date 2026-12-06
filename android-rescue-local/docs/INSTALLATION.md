# Installation and launch

## Requirements

- macOS on Apple Silicon or Intel (the operator workspace is Python/macOS portable; Apple Silicon is supported)
- Python 3.9 or newer at `/usr/bin/python3` or on `PATH`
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

## Optional unsigned app bundle

```bash
cd android-rescue-local
./scripts/build_macos_app.sh
```

Copy `dist/Android Rescue Local.app` to Applications if desired. This is an unsigned, unnotarized local convenience bundle. macOS Gatekeeper may require explicit approval; do not claim notarized installation. The bundle still requires `adb` on `PATH`.

## Compatibility CLI

```bash
./android-rescue.command --cli --help
```

## Credential and authorization requirements

The device owner must unlock the phone and authorize this Mac when Android prompts. Wireless pairing codes are entered by the operator and are not stored by the workspace.
