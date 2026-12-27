# Android Rescue Bridge · system map

## Companion R0.7 workflow map

- My Devices on the phone
  - First time → add computer → choose folders → screen lock → send invitation → compare code → Trust Mac
  - Turn on ongoing recovery → screen lock → consent → save emergency stop code → optional battery Unrestricted
  - Later → nothing; status, restrictions, pause, turn off, activity and Stop stay in My Devices and the notification
- My Devices on the Mac (`Rescue-R07.command` → Open My Devices)
  - Phone online, offline, paused or needs attention → Quick Rescue or Browse → waits for the next check-in → verified copy
  - Keep a copy → scheduled incremental copies, phone decides Wi-Fi and charging
  - Lost Mac → emergency stop code from any computer
- [Owner tests](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R07.md) → smoke → restart → unavailable → independent networks → extended

## Companion R0.6 workflow map

- Rescue this phone
  - Select folders → paste private request → send reply → compare codes → Allow or Deny
  - During sharing → progress and countdown → Stop immediately or let access expire
  - Connection lost → check Mac receipt → use a fresh request for direct recovery
- My Devices
  - First time → add computer → select folders → screen lock → compare → Trust Mac
  - Later → make available for 30 minutes → screen lock → recover on the Mac
  - Privacy → Stop → review connection history → remove computer → forget on Mac
- [Owner tests](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE.md)
  - Private Wi-Fi → verified setup → relay Stop → screen off → Wi-Fi resume → filtered results

## Local and original Remote bridge

[Owner guide](README.md) · [Project state](../docs/PROJECT_STATE.md)

```mermaid
flowchart TD
  subgraph Local
  Browser[Mac browser] --> Service[Local Python workspace]
  Service <--> ADB[Mac Android Platform Tools]
  ADB <-->|USB or local Wi-Fi| Phone[Authorized Android phone]
  Service --> Journal[Private SQLite records]
  Service --> Copies[Chosen Mac folder]
  end
  subgraph Remote_prototype
  Mac[Mac bridge] <--> Relay[Self-hosted TLS relay]
  Relay <--> Agent[Visible Android agent]
  end
```

Local needs no relay or cloud account. The phone owner controls debugging approval. Keep the launch URL and saved files private. [Local details](../android-rescue-local/ARCHITECTURE.md) · [Remote boundaries](../android-rescue-remote/README.md)
