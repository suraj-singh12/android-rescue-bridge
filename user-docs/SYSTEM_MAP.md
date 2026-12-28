# Android Rescue Bridge · system map

## Companion R0.12 workflow map

- Connect my device: pair once (kept from R0.9–R0.11) · Recover files: **Open files** / Quick Rescue (direct, unchanged)
- Keep selected files synchronised: phone → My Devices → tick → choose recovery folders → Turn on → the Mac sets itself up (nothing to type)
- A synchronisation: Mac asks (setup, every 6 h, **Synchronise now**) or the phone's **Synchronise now** → notification with what is left, speed, time left, **Stop** → ends by itself when the Mac has everything
- Direct path, or Syncthing's relays when there is none; the Mac keeps earlier versions; saved copies snapshot complete states
- Phone not reachable directly → the Mac shows the synchronised folders and **Synchronise now**; the slow mailbox only for a few small files
- Pause or stop: **Stop** in the notification · untick to turn off · Remove device: **Remove computer** / **Forget this phone** (files on the Mac stay)
- [Owner tests](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R012.md): `quick` (15–20 min) → `sync-relay` → `sync-1gib` → `sync-off` · [Mind map](../android-rescue-remote/companion-r03/preserved-evidence-r012/MINDMAP.md)

## Companion R0.11 workflow map

- Storage the Mac can reach when you allow it: **Folders I choose** (default) or **All shared storage** (your choice + Android's All files access); unattended recovery always uses chosen folders only
- Approval on the phone: Where (folders | all shared storage) · view only or changes · 15/30/60 min · Stop, end time, turning off All files access or removing the computer ends it
- Whole folders: download (structure, empty folders, verified) · upload (picker or drag and drop) · copy and move on the phone · keep both, skip or replace · pause, resume, retry · Put back from the trash
- [Owner tests](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R011.md): `quick` (10–15 min) → extended phases · [Integration readiness](../android-rescue-remote/companion-r03/docs/INTEGRATION_READINESS_R011.md) · [Mind map](../android-rescue-remote/companion-r03/preserved-evidence-r011/MINDMAP.md)

## Companion R0.10 workflow map

- One app on each side: Companion on the phone (updates R0.9 in place) and My Devices on the Mac
- **Open files** (read-only, no phone tap): browse → storage → search → preview → download with SHA-256 receipts → retry or cancel
- **Manage files…**: Mac asks → phone notification → owner allows 15/30/60 min → upload (verified, resumable) · new folder · rename · copy · move · replace · delete to the dated trash → Stop or end time
- Folders for changes are chosen separately on the phone (**Changes from my Mac**); other shared folders stay read-only
- Optional: saved copies (R0.9), Syncthing-Fork for continuous copies, ntfy for instant wake; Syncthing is not embedded ([why](../android-rescue-remote/companion-r03/preserved-evidence-r010/SYNCTHING_EMBEDDING.md))
- [Owner tests](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R010.md) → smoke → manage-stop → decline → export · [Mind map](../android-rescue-remote/companion-r03/preserved-evidence-r010/MINDMAP.md)

## Companion R0.9 workflow map

- My Devices on the phone and Mac (R0.7/R0.8 pairing kept; R0.9 app optional, installed beside R0.8)
- Automatic copy → verified copies on the Mac → **saved copy** (restic, encrypted, dated) → optional off-Mac copy (USB, NAS, existing storage)
- Optional continuous copies: Syncthing-Fork on the phone → Syncthing on the Mac (receive-only, versions) → saved copies
- Recover: **Rescue now** (live phone) or **Recover from saved copies** (any date, phone not needed); new computer: restic + recovery code
- [Owner tests](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R09.md) → smoke → saved → offmac → (providers → syncthing) → R0.8 phases still open → export
- [Engines compared](../android-rescue-remote/companion-r03/preserved-evidence-r09/ENGINES.md) · [Mind map](../android-rescue-remote/companion-r03/preserved-evidence-r09/MINDMAP.md)

## Companion R0.8 workflow map

- My Devices on the phone (R0.7 pairing and consent are kept)
  - Optional → Faster response → Instant wake (needs the free ntfy app)
  - Optional → Slow fallback for small files → Allow slow fallback
  - While charging → checks about every 5 minutes, nothing to do
- My Devices on the Mac (`Rescue-R08.command` → Open My Devices)
  - Quick Rescue or Browse → instant wake if on → direct copy over IPv6, a mapped router port, IPv4 or TCP
  - No direct path and fallback ticked on both sides → small files slowly through the encrypted mailbox
  - Forget this phone → notice reposted for 30 days
- [Owner tests](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R08.md) → smoke → independent → wake → fallback if needed → restart → unavailable → extended → export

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
