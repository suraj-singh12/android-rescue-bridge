# Syncthing in Companion: reassessment under All files access (R0.11)

**Decision: still not embedded** ([D-88](../docs/DECISIONS.md)). The optional separate Syncthing-Fork integration (R0.9, D-68) stays as it is: off by default, used only for continuous copies, Syncthing's relays only for Syncthing's own traffic.

## Why reassess

R0.10's rejection ([report](../preserved-evidence-r010/SYNCTHING_EMBEDDING.md)) rested first on storage: Syncthing works on file paths and needs All files access, which Companion forbade. R0.11 adds All files access to the experimental variant (D-81), so that blocker is gone there. The other reasons were measured again with one focused prototype.

## Prototype: on-demand engine

`TestR011SyncthingOnDemand` ([source](../core/internal/stsync/ondemand_test.go), [results](results/syncthing-ondemand.csv)) runs the real Syncthing v2.2.0 the way Companion would run it: started only for a window, one send-only folder offered to the Mac's receive-only folder, then stopped; a second window after 5 edits and 1 new photo. Host (Linux amd64), loopback, discovery and relays off: a model of the Android lifecycle, not Android.

| Window | Engine ready | In sync after start | Phone-side CPU | Phone-side peak memory |
|---|---|---|---|---|
| First (1,041 files, 281 MiB) | 0.32 s | 4.1 s | 2.5 s | 92 MiB |
| Incremental (6 changed) | 0.30 s | 2.3 s | 1.0 s | 51 MiB |

On-demand execution works and avoids the continuous service, but about 2 s of each window is Syncthing's own connection and index exchange, and the memory is 2.5–5 times Companion's agent (about 20 MiB, [bench-r011.csv](results/bench-r011.csv)).

## Packaging

Measured by adding Syncthing-Fork v2.2.0.2's `libsyncthingnative.so` to the R0.11 APK ([details](results/syncthing-apk-size.txt)):

| Packaging | APK | Change |
|---|---|---|
| Today | 24.3 MB | — |
| Engine stored like Companion's core (page-aligned), arm64 only | 65.2 MB | +40.9 MB |
| Both ABIs Companion ships (arm64, x86_64) | 108.5 MB | +84.2 MB |
| Compressed (slower install, extracted on the phone), arm64 only | 38.6 MB | +14.3 MB |

## Assessment

| Dimension | Finding |
|---|---|
| Storage | No longer blocking in the experimental variant; the restricted variant still could not run it (no paths). |
| Lifecycle | On demand works (above); continuous sync, Syncthing's main value, would still need a resident service, which Companion's invariants forbid. |
| Size | +41 MB per ABI stored, +14 MB per ABI compressed. |
| Memory and battery | 51–92 MiB per window versus about 20 MiB for Companion's agent. |
| Security | A second Go runtime, its own device keys, discovery, relay use and listening ports beside Companion's pinned-TLS stack; a larger surface reaching all shared storage. |
| Licence | MPL-2.0 permits redistribution with notices and source for MPL files; not blocking. |
| Maintenance | Companion would have to follow Syncthing releases and Android packaging changes; the official Android wrapper was discontinued for that reason. |
| Benefit | Live recovery and folder operations (R0.11) and saved copies (R0.9) already cover recovery without a second app. Syncthing's unique benefit, copies while the Mac is away through an untrusted helper, stays available with the separate app. |

Embedding is neither clearly beneficial nor clearly safe, so it is not done. Revisit if Syncthing gains an embeddable library mode without its own network stack, or if owners need continuous copies without installing Syncthing-Fork.
