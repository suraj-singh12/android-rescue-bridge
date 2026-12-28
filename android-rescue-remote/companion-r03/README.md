# Rescue Companion · R0.12 owner evaluation

[Owner testing guide](docs/PHYSICAL_ACCEPTANCE_R012.md) · [What was tested](preserved-evidence-r012/QUALIFICATION.md) · [R0.11 and R0.12 compared](preserved-evidence-r012/PERFORMANCE.md) · [Security](preserved-evidence-r012/SECURITY.md) · [Integration readiness](docs/INTEGRATION_READINESS_R012.md) · [Licences and source](preserved-evidence-r012/NOTICES.md) · [Gallery](preserved-evidence-r012/gallery/desktop/README.md)

R0.12 builds synchronisation into Companion. Turn on **Keep selected files synchronised** on the phone, choose folders, and the Mac sets itself up over the existing pairing: no second app, no device ID, no Syncthing page. Companion runs its built-in Syncthing engine only inside a visible notification with Stop, when the Mac asks (about every 6 hours) or when you tap **Synchronise now**, and stops it when the Mac has everything. The phone only sends; the Mac keeps earlier versions of files you change or delete, and saved copies. When no direct path exists, files travel through Syncthing's own relays, of any size, end-to-end encrypted. Both sides show what is left, the speed and the time left. If live recovery cannot reach the phone, the Mac points to the synchronised folders; the slow mailbox stays only for a few small files. ABI-specific APKs (arm64 20.7 MB, universal 42.7 MB). Host evidence only; owner acceptance pending.

> **R0.11** · [Previous owner evaluation](preserved-evidence-r011/README.md) · [R0.11 guide](docs/PHYSICAL_ACCEPTANCE_R011.md)

## Rescue Companion · R0.11 owner evaluation (historical)

[Owner testing guide](docs/PHYSICAL_ACCEPTANCE_R011.md) · [What was tested](preserved-evidence-r011/QUALIFICATION.md) · [Security](preserved-evidence-r011/SECURITY.md) · [Integration readiness](docs/INTEGRATION_READINESS_R011.md) · [Syncthing decision](preserved-evidence-r011/SYNCTHING_INTEGRATION.md) · [Gallery](preserved-evidence-r011/gallery/desktop/README.md) · [Handoff](../../docs/HANDOFF.md)

R0.11 completes file management. The Mac now downloads, uploads, copies and moves whole folders, keeping their structure and empty folders, with pause, resume, retry, overall progress and verified receipts; taken names are kept, skipped or (on request) replaced with the old file in the trash, and **Put back** restores deleted items. The owner can also let the Mac reach **all shared storage** (photos, videos, downloads, documents, recordings, the SD card) without choosing each folder: only after choosing it in My Devices, turning on Android's All files access, and approving each session on the phone. `Android/data`, `Android/obb` and other apps' private data stay out of reach. Unattended recovery still uses only the folders chosen in Android's picker. A restricted build without All files access is included. Syncthing stays optional and separate. Updates R0.10 in place. Debug evaluation only, qualified on a host. R0.10 material below is historical.

> **R0.10** · [Previous owner evaluation](preserved-evidence-r010/README.md) · [R0.10 guide](docs/PHYSICAL_ACCEPTANCE_R010.md)

## Rescue Companion · R0.10 owner evaluation (historical)

[Owner testing guide](docs/PHYSICAL_ACCEPTANCE_R010.md) · [What was tested](preserved-evidence-r010/QUALIFICATION.md) · [Security](preserved-evidence-r010/SECURITY.md) · [Syncthing embedding](preserved-evidence-r010/SYNCTHING_EMBEDDING.md) · [Gallery](preserved-evidence-r010/gallery/desktop/README.md) · [Handoff](../../docs/HANDOFF.md)

R0.10 makes Companion and the Mac app one live recovery and file management tool. **Open files** browses the phone's shared folders from the Mac, shows free space, searches, previews pictures and text, and downloads with SHA-256 receipts, without touching the phone. **Manage files…** asks the phone's owner; after **Allow changes** (15, 30 or 60 minutes) the Mac can upload, create folders, rename, copy, move and delete to a dated trash, only in folders the owner opened for changes. Nothing is erased and names never clash. No other app is needed: Syncthing and the ntfy wake app stay optional, and Syncthing is not embedded because it would need all-files access. R0.10 updates R0.9 in place. No account, server or payment. Debug evaluation only, qualified on a host. R0.9 material below is historical.

> **R0.9** · [Previous owner evaluation](preserved-evidence-r09/README.md) · [R0.9 guide](docs/PHYSICAL_ACCEPTANCE_R09.md)

## Rescue Companion · R0.9 owner evaluation (historical)

[Owner testing guide](docs/PHYSICAL_ACCEPTANCE_R09.md) · [Engines compared](preserved-evidence-r09/ENGINES.md) · [What was tested](preserved-evidence-r09/QUALIFICATION.md) · [Security](preserved-evidence-r09/SECURITY.md) · [Gallery](preserved-evidence-r09/gallery/desktop/README.md) · [Handoff](../../docs/HANDOFF.md)

R0.9 adds saved copies: each automatic copy becomes a dated, encrypted saved copy on the Mac (restic), so files can be recovered when the phone is lost, broken or switched off, and with a written recovery code on any computer. Optionally a second encrypted copy goes to a USB drive, a NAS or storage the owner already has, and folders can stay continuously up to date through the owner's Syncthing-Fork app. The R0.8 pairing keeps working; the R0.9 phone app installs beside R0.8. No account, server or payment. Debug evaluation only, qualified on a host. R0.8 material below is historical.

> **R0.8** · [Previous owner evaluation](preserved-evidence-r08/README.md) · [R0.8 guide](docs/PHYSICAL_ACCEPTANCE_R08.md)

## Rescue Companion · R0.8 owner evaluation (historical)

[Owner testing guide](docs/PHYSICAL_ACCEPTANCE_R08.md) · [What was tested](preserved-evidence-r08/QUALIFICATION.md) · [Internet reliability](preserved-evidence-r08/CONNECTIVITY.md) · [Security](preserved-evidence-r08/SECURITY.md) · [Gallery](preserved-evidence-r08/README.md#gallery) · [Handoff](../../docs/HANDOFF.md)

R0.8 updates R0.7 in place and keeps its pairing. More network pairs connect directly: over IPv6 when both networks have it, through a port mapped on the Mac's home router, or over TCP. The phone answers in about 5 minutes while charging, or within seconds with the optional free ntfy app for instant wake. On networks that still cannot connect, the owner may allow a slow encrypted fallback for small files. No account, server or payment. Debug evaluation only, qualified on a host; nothing ran on a phone, a Mac or the public internet. R0.7 material below is historical.

> **R0.7** · [Previous owner evaluation](preserved-evidence-r07/README.md) · [R0.7 guide](docs/PHYSICAL_ACCEPTANCE_R07.md)

## Rescue Companion · R0.7 owner evaluation (historical)

[Owner testing guide](docs/PHYSICAL_ACCEPTANCE_R07.md) · [What was tested](preserved-evidence-r07/QUALIFICATION.md) · [Internet connectivity](preserved-evidence-r07/CONNECTIVITY.md) · [Security](preserved-evidence-r07/SECURITY.md) · [Gallery](preserved-evidence-r07/README.md#gallery) · [Handoff](../../docs/HANDOFF.md)

Pair your own phone once, turn on ongoing recovery once, then recover from your Mac without touching the phone. The phone checks a free encrypted mailbox about every 15 minutes and copies directly to the Mac when the networks allow it. No account, server or payment. Debug evaluation only; some networks cannot connect directly. R0.6 material below is historical.

> **R0.6** · [Previous owner evaluation](preserved-evidence-r06/README.md) · [R0.6 guide](docs/PHYSICAL_ACCEPTANCE.md)

## Rescue Companion · R0.6 owner evaluation (historical)

[Try the debug kit](docs/PHYSICAL_ACCEPTANCE.md) · [What works](preserved-evidence-r06/QUALIFICATION.md) · [Gallery](preserved-evidence-r06/gallery/README.md) · [Security](preserved-evidence-r06/SECURITY.md) · [Handoff](../../docs/HANDOFF.md)

Use a private message for assisted rescue on compatible direct networks. My Devices remembers one Mac and selected folders. The owner starts each 30-minute availability window on the phone. The Mac needs a reachable local listener for personal recovery. No cloud fallback or wake service. Earlier milestones below are historical.

> **R0.5 owner evaluation** · [Design and maintenance](docs/DESIGN_R05.md) · [Handoff](docs/HANDOFF_R05.md) · [Mac acceptance](preserved-evidence-r05/PHYSICAL_ACCEPTANCE.md). Historical results below describe R0.3 and R0.4.

# Android Rescue Companion — R0.3 prototype (R0.4 security review)

R0.3 is an installable Android Companion prototype, with a desktop test client, a hardened zero-cost relay and the transport qualification. R0.4 added an independent security review with fixes (`docs/SECURITY_REVIEW_R04.md`) and a one-script physical acceptance procedure. It sits at the **physical acceptance gate** and is not integrated with Android Rescue Local, which is unchanged.

> All results come from simulations and host builds. Nothing ran on a physical phone, an emulator (none available) or a Mac. See [TEST_REPORT.md](docs/TEST_REPORT.md) (R0.3) and [QUALIFICATION_R04.md](docs/QUALIFICATION_R04.md) (R0.4).

| Directory | Contents |
|---|---|
| `core/` | Go module. Recovery protocol, session security, ICE+QUIC direct path, relay client, the gomobile `mobile` package, `arr-desktop` (macOS/Linux/Windows test client), `arr-phone` (host simulator), `arr-qualify` (suites) |
| `android/` | Java app `com.androidrescue.remote.companion`, Gradle build, Robolectric tests, TEST-ONLY signing, gomobile pipeline |
| `relay-worker/` | Cloudflare Worker + SQLite Durable Objects relay v0.3: fail-closed, admission tokens, quota governor, rate limit. **Deployment disabled.** |
| `bench/transport/` | Identical-condition comparison of Pion, tuned Pion, ICE+QUIC and iroh |
| `spec/mobile_api.go` | Go ↔ Android contract |
| `docs/` | This documentation |
| `acceptance/` | R0.4 physical acceptance script for macOS (`accept-mac.sh`), shared session checks (`lib.sh`) and the host rehearsal (`rehearse-host.sh`) |

| Document | Purpose |
|---|---|
| [TRANSPORT_SELECTION.md](docs/TRANSPORT_SELECTION.md) | Comparison and final transport recommendation |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | How the Companion, core, desktop and relay fit together |
| [THREAT_MODEL.md](docs/THREAT_MODEL.md) | Updated threat model |
| [DECISIONS.md](docs/DECISIONS.md) | D-23…D-41 |
| [ROADMAP.md](docs/ROADMAP.md) | Gates and next items |
| [TEST_REPORT.md](docs/TEST_REPORT.md) | Results, defects fixed, limits |
| [PHYSICAL_ACCEPTANCE.md](docs/PHYSICAL_ACCEPTANCE.md) | R0.4 device procedure: one script on a Mac (`acceptance/`) |
| [SECURITY_REVIEW_R04.md](docs/SECURITY_REVIEW_R04.md) | R0.4 independent security review: findings SR-01…SR-19 |
| [QUALIFICATION_R04.md](docs/QUALIFICATION_R04.md) | R0.4 qualification record (host and simulation evidence) |
| [HANDOFF_R04.md](docs/HANDOFF_R04.md) | R0.4 handoff and next safe action |
| [REPRODUCE.md](docs/REPRODUCE.md) | Commands |
| `relay-worker/docs/` | Relay design, wire protocol, terms review |
| `android/docs/` | Android test environment, core integration notes |
