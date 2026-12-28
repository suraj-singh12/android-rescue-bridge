# R0.10 mind maps

GitHub renders these Mermaid diagrams. [Evidence index](README.md) · [Decisions D-73–D-80](../docs/DECISIONS.md)

## One app, two access modes

```mermaid
mindmap
  root((Companion + Mac app))
    Live recovery · read-only
      no tap on the phone
      authorised ∩ granted folders
      browse · storage · search · preview
      download · SHA-256 · receipts · retry
      every change refused
    File management · owner approves each time
      request → notification → Allow 15/30/60 min
      only folders opened for changes
      upload · resume · verified before it appears
      new folder · rename · copy · move
      delete and replace → dated trash
      names never clash
      Stop · end time · remove folder · remove computer
    Saved copies · optional (R0.9)
      restic on the Mac
      recover with the phone gone
    Optional other apps
      Syncthing-Fork · continuous copies (not embedded)
      ntfy · instant wake (not embedded)
```

## Decisions

```mermaid
mindmap
  root((R0.10 decisions))
    D-73 two modes in one app
    D-74 closed change set, no erase
    D-75 owner approval per session
    D-76 verified resumable uploads
    D-77 loopback live page
    D-78 no embedded Syncthing
      needs all-files access
      +41 MB per ABI
      continuous service
    D-79 same package and key as R0.9
    D-80 wake app stays optional
```

## Request flow

```mermaid
sequenceDiagram
  participant M as Mac app
  participant B as Encrypted mailbox
  participant P as Companion
  participant O as Phone owner
  M->>B: request (kind manage)
  P->>B: check-in (about 15 min, or instant wake)
  B-->>P: action ask (never serve)
  P->>O: notification "Your Mac asks to change files"
  O->>P: Allow changes · 30 min
  P->>M: visible window, folders opened for changes, until
  M->>P: put · mkdir · rename · copy · move · trash
  P-->>M: verified result, collision-safe name, trash path
  O->>P: Stop (any time)
```
