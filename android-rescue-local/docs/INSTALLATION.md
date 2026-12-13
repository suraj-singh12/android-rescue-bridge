# Installation and launch

## Requirements

- macOS 13 or newer. The bundle uses the host Python and ADB on Apple Silicon or Intel. See release provenance for the tested build architecture.
- Python 3.9 or newer on `PATH`. Use a supported Python version, such as 3.12 or 3.13.
- Android platform-tools providing `adb` on `PATH`; Homebrew install: `brew install --cask android-platform-tools`
- Optional `scrcpy` only for interactive screen control: `brew install scrcpy`
- An authorized Android device with USB debugging or wireless debugging enabled

No Python package installation is required for the operator workspace. It uses the Python standard library and ordinary local `adb` commands.

## Install the released application

1. Install [Android platform-tools](https://developer.android.com/tools/releases/platform-tools) and Python. If you use Homebrew, install ADB with `brew install --cask android-platform-tools`.
2. Download the [macOS app ZIP](https://github.com/suraj-singh12/android-rescue-bridge/releases/download/v3.0.0/android-rescue-local-3.0.0-macos-app.zip) or [portable ZIP](https://github.com/suraj-singh12/android-rescue-bridge/releases/download/v3.0.0/android-rescue-local-3.0.0-portable.zip). Compare the output of `shasum -a 256` on the ZIP with `SHA256SUMS.txt` on the [release page](https://github.com/suraj-singh12/android-rescue-bridge/releases/tag/v3.0.0).
3. Extract the ZIP using Archive Utility. Open **Android Rescue Local.app** or run `./android-rescue.command` from the extracted portable folder. Both use the Mac’s installed Python and ADB. The app is unsigned and unnotarized, so macOS may require explicit Gatekeeper approval.
4. Connect the phone and approve Android’s debugging prompt. Follow the [operator guide](USER_GUIDE.md#1-connection) to verify the phone and choose a copy workflow.

The launcher opens a loopback-only browser workspace with a per-launch token. Keep the launch URL private.

## Run from a source checkout

From the repository root:

```bash
cd android-rescue-local
./android-rescue.command
```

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
