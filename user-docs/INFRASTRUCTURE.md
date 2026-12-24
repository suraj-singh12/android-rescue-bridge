# Android Rescue Bridge · infrastructure

[Owner guide](README.md) · [Project state](../docs/PROJECT_STATE.md)

| Where | What runs there | Who controls it |
|---|---|---|
| Mac | macOS 13+, Python 3.9+, adb and browser | Operator keeps the launch token and transfer records private |
| Phone | Android debugging over USB or local Wi-Fi | Owner authorizes the Mac and can revoke access |
| GitHub | Source, automated checks and Local ZIPs | Maintainers review changes and owner approves publication |
| Remote only | Android agent, Mac bridge and self-hosted relay | Phone owner stops access and relay operator protects credentials |

The Local workspace only listens on this Mac. Optional scrcpy interaction can change the phone. [Security and privacy](../android-rescue-local/docs/SECURITY.md)
