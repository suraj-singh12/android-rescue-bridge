# Android Rescue Bridge

Android Rescue Bridge is a macOS-centered repository for **authorized** Android rescue and device-support workflows. It contains two deliberately separate products:

| Project | Purpose | Status |
| --- | --- | --- |
| [Android Rescue Local](android-rescue-local/README.md) | Local loopback operator workbench and compatibility CLI for preserving ADB-readable data on a Mac | Owner-tested workspace on `dev`; release qualification and remaining physical checks are tracked separately |
| [Android Rescue Remote](android-rescue-remote/README.md) | Self-hosted remote-access bridge and Android agent prototype | Separate prototype scope; not part of the Local closure validation |

Use **Local** when the device is connected by USB or reachable local wireless ADB. Use **Remote** only for its separately documented authorized remote-access workflow. The projects are not currently validated as one end-to-end composition.

## Quick start — Android Rescue Local

```bash
brew install --cask android-platform-tools
brew install scrcpy   # optional
cd android-rescue-local
./android-rescue.command
```

The launcher opens a local browser workspace at a loopback address with a random per-launch token. Connect an authorized Android device, approve Android's normal debugging prompt, choose a case and start a targeted, selective or broad rescue operation.

Detailed entry points:

- [Operator installation](android-rescue-local/docs/INSTALLATION.md)
- [Operator guide](android-rescue-local/docs/USER_GUIDE.md)
- [Project understanding](android-rescue-local/docs/PROJECT_UNDERSTANDING.md)
- [Architecture](android-rescue-local/ARCHITECTURE.md)
- [Testing and evidence rules](android-rescue-local/docs/TESTING.md)
- [Performance evidence](android-rescue-local/docs/PERFORMANCE.md)
- [Contributor guide](android-rescue-local/docs/DEVELOPMENT.md)
- [Release and branch policy](android-rescue-local/docs/RELEASING.md)

## Safety and authorization boundaries

Both tools require normal device-owner authorization. Neither bypasses screen locks, encrypted vaults, Android sandboxing, Private Space/Secure Folder, hardware-backed keys or app authentication. Android Rescue Local does not expose ADB as an internet-facing service and does not implement stealth collection, credential extraction or hidden background access.

Recovered data can be highly sensitive. Case directories, device logs, personal path inventories and real diagnostics must never be committed to this repository.

## Validation position

CI qualifies Local on macOS and Linux with the full regression suite, stateful ADB, executable Android-format metadata probes, desktop browser checks and extracted distributions. The owner reported successful physical copying after #49. Remaining device-specific acceptance is tracked separately. [Testing guide](android-rescue-local/docs/TESTING.md) · [Physical evidence](https://github.com/suraj-singh12/android-rescue-bridge/issues/38#issuecomment-7674623670)

## Contributing

Read the repository instructions in [AGENTS.md](AGENTS.md), then the local project instructions in [android-rescue-local/AGENTS.md](android-rescue-local/AGENTS.md). Use issue-specific branches and PRs to `dev`. The owner separately authorizes stable promotion and publication. [Release policy](android-rescue-local/docs/RELEASING.md)
