# Android Rescue Bridge · release cycle

[Owner guide](README.md) · [Project state](../docs/PROJECT_STATE.md)

```mermaid
flowchart TD
  Stable[Approved stable commit] --> Ref[Matching release branch]
  Ref --> CI[Build and smoke-test both ZIPs]
  CI --> Evidence[Check provenance and owner device evidence]
  Evidence --> Gate[Owner dispatch and protected approval]
  Gate --> Tag[Version tag and GitHub Release]
```

Local ships as a Mac app and portable folder. Keep the tag and checksums with the source revision. A published fix uses a new version. [Release policy](../android-rescue-local/docs/RELEASING.md)
