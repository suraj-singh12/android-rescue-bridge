# Android Rescue Bridge · architecture

## Companion R0.7 architecture map

- Phone → persisted check-in about every 15 minutes → sealed public mailbox (ntfy.sh) → request from the paired Mac?
  - Yes → visible window with Stop → ICE offers through the mailbox → direct pinned QUIC → verified copy on the Mac
  - No → encrypted presence about hourly → Mac shows last seen
- Mailbox sees addresses, times and sizes, never files or keys. No internet relay: some network pairs cannot connect.

[Connectivity](../android-rescue-remote/companion-r03/preserved-evidence-r07/CONNECTIVITY.md) · [Technical details](../android-rescue-remote/companion-r03/docs/ARCHITECTURE.md)

## Companion R0.6 architecture map

- Phone → owner-selected Android folders → read-only service with Stop and expiry
  - Assisted → single session and visible code comparison
  - My Devices → encrypted pairing, one Mac and an explicit availability window
- Connection → authenticated encryption
  - Two private messages → direct network path if possible
  - Local test listener → direct path or encrypted relay on a reachable private network
- Mac preview → verified partial copy → SHA-256 receipt → new file without replacing originals

There is no public fallback or remote wake. [Capability matrix](../android-rescue-remote/companion-r03/preserved-evidence-r06/QUALIFICATION.md) · [Technical details](../android-rescue-remote/companion-r03/docs/ARCHITECTURE.md)

## Local and original Remote bridge

[Owner guide](README.md) · [Project state](../docs/PROJECT_STATE.md)

```mermaid
flowchart TD
  Connect[Verify the phone] --> Pick[Choose files and destination]
  Pick --> Review[Review exclusions and gaps]
  Review --> Start[Start copy]
  Start --> Check[Recheck phone and paths]
  Check --> Save[Save without overwriting]
  Save --> Verify[Verify saved files in Transfers]
```

A local checksum checks the Mac copy. [Comparison with the phone](../android-rescue-local/docs/SOURCE_VERIFICATION.md) is available only for eligible files. Open important copies before retiring a phone. [Sending files and installing new apps](../android-rescue-local/docs/OUTBOUND.md) require their own review.
