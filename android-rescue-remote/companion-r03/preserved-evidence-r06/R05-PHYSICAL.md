# R0.5 · physical observations carried into R0.6

Source is the owner's milestone report. Samsung SM-M566B, Android 17 / API 37 and Apple Silicon Mac with 8 GB RAM. The reference branch is [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84). Exact installed build, kit revision, dates and raw diagnostics could not be independently verified.

- Owner observed direct recovery of 23 files including a 512 MiB file at approximately 8.7 MiB/s, SHA-256 verification, overwrite protection, consent, expiry, reboot safety and rejection of a second key.
- Forced relay and screen-off attempts disconnected before confirmed approval. Wi-Fi recovery and mid-transfer revocation remain unqualified. Empty JSON, repeated setup/copy with --resume and a stale R0.4 archive name were reported.
- Available for comparison were the [original scripts](https://github.com/suraj-singh12/android-rescue-bridge/tree/6b3478f310e7572532c9f504c43b16ad503995fb/android-rescue-remote/companion-r03/acceptance) and original R0.5 delivery. The corrected Mac kit, repair patch and physical ZIP were absent from the available files and PR. No claim of importing that patch or inspecting those originals. The repair here was implemented independently against the reported requirements.
- If originals become available, record hashes privately, review locally for identities and secrets, compare the repair and preserve only reviewed extracts in a new linked directory. Never rename or replace the historical record. [Original R0.5 instructions](../preserved-evidence-r05/PHYSICAL_ACCEPTANCE.md).

The desktop watchdog failure was reproduced separately on a host. The physical cause and resolution require a repeat on the device. See [qualification](QUALIFICATION.md).
