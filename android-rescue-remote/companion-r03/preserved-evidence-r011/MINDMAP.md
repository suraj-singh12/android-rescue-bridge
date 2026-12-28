# R0.11 mind maps

GitHub renders these Mermaid diagrams. [Evidence index](README.md) · [Decisions D-81–D-89](../docs/DECISIONS.md) · [Integration readiness](../docs/INTEGRATION_READINESS_R011.md)

## What the Mac can reach

```mermaid
mindmap
  root((Companion R0.11))
    Without a tap · read only
      folders chosen in Android's picker
      live browsing, preview, download, verify
      background, after restart
    Approved on the phone each time
      Where
        Folders I chose for changes
        All shared storage (if chosen in My Devices and allowed in Android)
      What
        view and download only
        or changes too
      15, 30 or 60 minutes
      Stop · end time · turn off All files access · remove computer
    Never
      Android/data and Android/obb
      other apps' private data, system files
      permanent delete, overwrite in place
```

## Folder operations

```mermaid
mindmap
  root((Whole folders))
    Download to Mac
      structure and empty folders
      keep both or skip
      every file SHA-256
    Upload from Mac
      folder picker
      drag and drop keeps empty folders
      keep both, skip or replace
    Copy and move on the phone
      merge or keep both folders
      into itself refused
      across storage areas: copy, then trash
    Control
      pause, resume, cancel, retry
      overall and per-file progress
      Done only when everything arrived
      receipts
    Trash
      dated folders with origin
      Put back
```

## The stack

```mermaid
flowchart LR
  E[experimental/rescue-remote 2bb79e04] --> A[#84 R0.5] --> B[#85 R0.6] --> C[#86 R0.7] --> D[#87 R0.8] --> F[#88 R0.9] --> G[#89 R0.10] --> H[R0.11]
```
