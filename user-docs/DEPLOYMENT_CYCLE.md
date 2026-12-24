# Android Rescue Bridge · installation and recovery

[Owner guide](README.md) · [Project state](../docs/PROJECT_STATE.md)

```mermaid
flowchart TD
  Get[Download one ZIP and checksum list] --> Verify{Checksum matches?}
  Verify -->|No| Stop[Stop and check the release]
  Verify -->|Yes| Open[Extract and launch]
  Open --> Approve[Approve this Mac on Android]
  Approve --> Work[Review and start]
  Work -->|Interrupted| Resume[Reconnect same phone and check Transfers]
```

The v3.1.0 packages are unsigned and unnotarized. Follow [installation](../android-rescue-local/docs/INSTALLATION.md). Keep the journal and destination together. Check completed files before retrying. For a regression, confirm older builds can read the case before switching back. [Recovery](../android-rescue-local/docs/TROUBLESHOOTING.md)
