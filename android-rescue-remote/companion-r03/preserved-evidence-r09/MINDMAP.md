# R0.9 mind maps

GitHub renders these Mermaid diagrams. [Engines](ENGINES.md) · [Evidence index](README.md)

## Recovery methods

```mermaid
mindmap
  root((Recover the owner's files))
    Rescue now · live phone
      Direct ICE + QUIC (R0.6–R0.8)
      IPv6 · Mac port mapping · ICE-TCP
      Small-file mailbox fallback (opt-in)
      Private network addresses kept in offers (R0.9)
    Saved copies · phone not needed (R0.9)
      restic on the Mac
        dated, encrypted, deduplicated
        test restore after every copy
        retention with unusual-change hold
      Off-Mac copy
        USB drive or NAS folder
        append-only rest-server
        existing storage through rclone
      Recovery code
        any computer with restic
    Continuous copies · optional (R0.9)
      Syncthing-Fork on the phone
      Syncthing on the Mac, receive-only + versions
      Syncthing relays when no direct path
      untrusted encrypted helper (beta)
```

## Decisions

```mermaid
mindmap
  root((R0.9 engines))
    Selected
      restic saved copies
        no account, no phone app
        works when the phone is dead
    Optional
      Syncthing
        large files on restrictive networks
        second app on the phone
      rclone
        transport only, owner's storage
    Deferred
      Tailscale / Headscale
        account or own server
        one VPN at a time on Android
    Rejected
      rclone crypt as the store
        deletions propagate, no versions
      Round Sync
        last release Sep 2024
      Google Drive via rclone
        own Google Cloud OAuth client now required
```
