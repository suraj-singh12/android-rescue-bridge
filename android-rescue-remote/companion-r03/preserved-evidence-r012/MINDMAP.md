# R0.12 mind maps

## Turning synchronisation on

```text
Phone: My Devices → Keep selected files synchronised → choose folders (recovery folders on internal storage, ≤ 12)
  → consent dialog (folders, Mac, visible windows, relays) → Turn on
  → next check-in: sync_offer {engine ID, folder ids + labels} (sealed, signed, paired channel)
Mac: tracker → syncOffer → own engine started → phone device added → receive-only folders with versions
  → sync_link {engine ID} → request kind "sync"
Phone: next check-in → SyncMac stored → request allowed (on · answered · Wi-Fi · charging · battery) → window
```

## One window

```text
PersistentService (notification: left · speed · time left · Stop)
  └ mobile.SyncEngine
      ├ end an orphan engine (pid file)
      ├ start libsyncthingnative.so (STMONITORED=1, Unix socket, API key)
      ├ configure: Mac only · chosen folders only · send-only · ignore rules
      ├ follow every second: connection (direct | relay), completion, rate, ETA
      └ end: done (3 checks) | idle 5 min | Stop | off | All files access withdrawn | 60 min | Android
Mac: receives · versions in .stversions · saved copy when complete · TDone to the phone
```

## When the phone is not directly reachable

```text
Quick Rescue / Open files
  ├ direct connection → live recovery (unchanged)
  └ waiting → "Camera, Documents are synchronised to this Mac (last complete …)" → Synchronise now
        → the phone's engine connects through Syncthing's relays when no direct path exists
        └ small files outside synchronised folders only → R0.8 mailbox (≈ 16 MB / 3 h, both owners' consent)
Phone gone for good → saved copies (R0.9) and the synchronised folders on the Mac
```
