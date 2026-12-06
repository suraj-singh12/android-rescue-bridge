# Android Rescue Bridge

Android Rescue Bridge is a macOS-centered repository for **authorized** Android rescue and device-support workflows. It contains two deliberately separate products:

| Project | Purpose | Status |
| --- | --- | --- |
| [Android Rescue Local](android-rescue-local/README.md) | Local loopback operator workbench and compatibility CLI for preserving ADB-readable data on a Mac | Inspection candidate on `dev`; synthetic/stateful validation only, physical-device acceptance pending |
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

## Safety and authorization boundaries

Both tools require normal device-owner authorization. Neither bypasses screen locks, encrypted vaults, Android sandboxing, Private Space/Secure Folder, hardware-backed keys or app authentication. Android Rescue Local does not expose ADB as an internet-facing service and does not implement stealth collection, credential extraction or hidden background access.

Recovered data can be highly sensitive. Case directories, device logs, personal path inventories and real diagnostics must never be committed to this repository.

## Validation position

The current Local inspection candidate has:

- 54/54 local regression tests passing on the integrated post-performance `dev` tree;
- a stateful full-stack ADB simulation harness;
- quantitative synthetic performance/stress evidence;
- scoped source-side checksum verification with explicit status boundaries.

The inspection environment had no Android emulator or physical device. Therefore all current connected evidence is **stateful simulator evidence**, not physical-device evidence. Hardware transport, OEM behavior, real Android permission prompts and physical throughput remain owner acceptance items listed in [TESTING.md](android-rescue-local/docs/TESTING.md).

## Contributing

Read the repository instructions in [AGENTS.md](AGENTS.md), then the local project instructions in [android-rescue-local/AGENTS.md](android-rescue-local/AGENTS.md). The closure programme uses issue-specific branches targeting `dev`; do not commit directly to or merge into `main`.
