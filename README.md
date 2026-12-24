# <img src="docs/images/rescue.svg" width="30" height="30" align="absmiddle" alt=""> Android Rescue

[Owner guides](user-docs/README.md) · [Handoff](docs/HANDOFF.md) · [Operating procedure](docs/SOP.md) · [Project state](docs/PROJECT_STATE.md)

Recover files from an authorized Android phone to your Mac. Send files and folders back over USB or local Wi-Fi without a cloud account or relay.

![macOS 13+ · USB · Local Wi-Fi](docs/images/platform.svg)

**[Download](#getting-started)** · [Guide](android-rescue-local/docs/USER_GUIDE.md) · [Releases](#release-history) · [Privacy](#security-and-privacy)

---

<picture>
  <source media="(max-width: 680px)" srcset="docs/images/rescue-compact.webp">
  <img src="docs/images/rescue.webp" alt="Android Rescue shows a verified phone and offers Quick Rescue, Browse files and Send to phone.">
</picture>

<p align="center"><em>Android Rescue Local v3.1.0 · Simulated phone with synthetic data.</em></p>

## What you can do

- **Recover files** by category in Quick Rescue or browse shared storage in Files.
- **Share files and folders** with your phone. Review conflicts before sending. Existing files stay intact.
- **Install new apps** from a standalone APK or a [split APK set](android-rescue-local/docs/OUTBOUND.md#install-apps). Updates aren’t supported.
- **Verify saved files** in Transfers. Reconnect the same phone to resume a copy or retry a send.
- **Use advanced tools** to open Phone Shell, export app installers or [collect a bug report](android-rescue-local/docs/ADVANCED_OPERATIONS.md).

## Getting started

**[Download for Mac](https://github.com/suraj-singh12/android-rescue-bridge/releases/download/v3.1.0/android-rescue-local-3.1.0-macos-app.zip)** · [Portable ZIP](https://github.com/suraj-singh12/android-rescue-bridge/releases/download/v3.1.0/android-rescue-local-3.1.0-portable.zip) · [SHA-256](https://github.com/suraj-singh12/android-rescue-bridge/releases/download/v3.1.0/SHA256SUMS.txt)

Both v3.1.0 downloads are **unsigned and unnotarized**. You need macOS 13+, Python 3.9+ and Android Platform-Tools, with `python3` and `adb` on your `PATH`.

1. **Verify the ZIP** before extracting it. Download the SHA-256 list and run `shasum -a 256 android-rescue-local-3.1.0-*.zip` in the download folder. Continue only if the result matches the entry for your ZIP in `SHA256SUMS.txt`.
2. **Open Android Rescue Local.app** or run `./android-rescue.command` from the extracted portable folder. See [Installation](android-rescue-local/docs/INSTALLATION.md) for Gatekeeper and CLI instructions.
3. **Connect your phone.** Unlock it, enable USB debugging, connect the cable and approve your Mac when prompted. You can also [pair over local Wi-Fi](android-rescue-local/docs/USER_GUIDE.md#1-connection).

## How it works

<picture>
  <source media="(max-width: 680px)" srcset="docs/images/workflow-compact.svg">
  <img src="docs/images/workflow.svg" alt="Authorize the Mac on Android, select files, review the destination, start the copy and verify the saved files.">
</picture>

Check the file list, exclusions and destination before choosing **Start copy**. If the scan was incomplete, acknowledge the gaps first.

**Transfers** shows a local SHA-256 check for each saved file. [Comparison with the phone](android-rescue-local/docs/SOURCE_VERIFICATION.md) is limited to eligible files when Android supports it. Open important files on your Mac before retiring the phone.

### Architecture

A local Python service connects the browser interface to the verified phone through Android Debug Bridge (ADB). It saves files in your chosen folder and keeps transfer receipts and resume information in SQLite on your Mac.

## Release history

| Local | Published | Source |
| :--- | :--- | :--- |
| [v3.1.0](https://github.com/suraj-singh12/android-rescue-bridge/releases/tag/v3.1.0) · [Notes](android-rescue-local/docs/CHANGELOG.md#310) | 22 Dec 2026 | [`ab2d211`](https://github.com/suraj-singh12/android-rescue-bridge/tree/ab2d211d83bd16ff42b8bf75740f4a88081a21b8) |
| [v3.0.0](https://github.com/suraj-singh12/android-rescue-bridge/releases/tag/v3.0.0) · [Notes](android-rescue-local/docs/CHANGELOG.md#300) | 13 Dec 2026 | [`e83bd3d`](https://github.com/suraj-singh12/android-rescue-bridge/tree/e83bd3d15c28876ac147f660d211c7975076b980) |

[v3.1.0 qualification and publication record](https://github.com/suraj-singh12/android-rescue-bridge/issues/71#issuecomment-7941855433)

## Developer resources

| Local guides | What you’ll find |
| :--- | :--- |
| <img src="docs/images/architecture.svg" alt="" align="absmiddle"> **[Internals](android-rescue-local/ARCHITECTURE.md)** | Services, device identity and storage |
| <img src="docs/images/terminal.svg" alt="" align="absmiddle"> **[Setup](android-rescue-local/docs/DEVELOPMENT.md)** | Run the workspace and CLI from source |
| <img src="docs/images/test.svg" alt="" align="absmiddle"> **[Testing](android-rescue-local/docs/TESTING.md)** | Browser checks, simulation and device tests |
| <img src="docs/images/release.svg" alt="" align="absmiddle"> **[Releases](android-rescue-local/docs/RELEASING.md)** | Build, qualify and publish archives |
| <img src="docs/images/guide.svg" alt="" align="absmiddle"> **[Docs](android-rescue-local/docs/README.md)** | Operator guides and engineering records |

## Security and privacy

Use Local only on phones you own or have permission to access. Android controls what ADB can read. Local cannot bypass a screen lock or app sandbox, recover deleted files or clone an entire phone.

The workspace listens only on loopback and uses a new token for each launch. Keep the launch URL, recovered files and transfer history private. [Report vulnerabilities privately](android-rescue-local/docs/SECURITY.md#report-a-security-concern).

## Android Rescue Remote

[Android Rescue Remote](android-rescue-remote/README.md) is a separate, self-hosted prototype for authorized support across networks. Its Android agent and relay are independent of Local.

## License

Local has [no project-wide license declaration](android-rescue-local/docs/RELEASING.md#repository-settings-for-the-owner). The [bundled terminal components](android-rescue-local/docs/TERMINAL_DEPENDENCIES.md) and [Android Rescue Remote](android-rescue-remote/LICENSE) have their own MIT licenses.
