# Android Rescue

**Recover the Android files that matter, on your Mac.**

Browse shared storage, choose exactly what to copy, and see what arrived. Android Rescue Local works over USB or local Wi-Fi using Android’s normal debugging authorization. The workspace runs on your Mac without a cloud account or relay.

**[Download for Mac](https://github.com/suraj-singh12/android-rescue-bridge/releases/download/v3.0.0/android-rescue-local-3.0.0-macos-app.zip)** · [Portable ZIP](https://github.com/suraj-singh12/android-rescue-bridge/releases/download/v3.0.0/android-rescue-local-3.0.0-portable.zip) · [v3.0.0 release notes and checksums](https://github.com/suraj-singh12/android-rescue-bridge/releases/tag/v3.0.0)

Requires macOS 13 or later, Python 3.9 or later, and Android platform-tools (`adb`). The app is unsigned and unnotarized. Follow the [installation guide](android-rescue-local/docs/INSTALLATION.md) for setup and launch.

![Android Rescue Local shows matching documents in a folder with two files checked before review.](android-rescue-local/docs/images/selective-recovery.webp)

*Android Rescue Local v3.0.0, shown with synthetic device data.*

## From phone to Mac

1. **Connect an authorized phone.** Enable USB debugging, connect the phone, then approve the prompt on Android. You can also [pair over local Wi-Fi](android-rescue-local/docs/USER_GUIDE.md#1-connection).
2. **Choose what matters.** Use **Quick Rescue** to discover photos, videos, audio, documents and more. Open **Files** to browse to an exact folder or file. Review the selection and destination before copying.
3. **Check the results.** **Transfers** shows what saved, what needs attention, and verification for each saved file. If a copy is interrupted, verify the same phone and resume.

For hands-on support, open **Phone Shell** in the terminal drawer or switch to **Power** for a full terminal workspace. [See the operator guide](android-rescue-local/docs/USER_GUIDE.md)

## Find your way

| I want to… | Start here |
| --- | --- |
| Install or troubleshoot Local | [Installation](android-rescue-local/docs/INSTALLATION.md) · [Troubleshooting](android-rescue-local/docs/TROUBLESHOOTING.md) |
| Learn what Local can access and verify | [Local product guide](android-rescue-local/README.md) · [Security and privacy](android-rescue-local/docs/SECURITY.md) |
| Understand or contribute to the project | [Documentation index](android-rescue-local/docs/README.md) · [Architecture](android-rescue-local/ARCHITECTURE.md) · [Contributing](android-rescue-local/docs/CONTRIBUTING.md) |

**Android Rescue Remote** is a separate, self-hosted prototype for owner-authorized support across networks. Its Android agent and relay are independent of the Local release. [Explore Remote](android-rescue-remote/README.md)
