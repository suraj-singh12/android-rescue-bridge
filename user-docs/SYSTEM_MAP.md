# Android Rescue Bridge · system map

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
