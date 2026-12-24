# Android Rescue Bridge · architecture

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
