# Android Rescue Bridge · owner guide

**Remote Companion R0.12 evaluation.** [Try it](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R012.md): Companion can now keep the folders you choose synchronised to your Mac by itself, with no second app and nothing to type. Turn it on on the phone; it runs only while a notification with Stop is shown, copies new and changed files, and your Mac keeps earlier versions of anything you change or delete. It still works when the phone and Mac are on different networks. The update keeps your pairing. [What was tested and what was not](../android-rescue-remote/companion-r03/preserved-evidence-r012/QUALIFICATION.md).

**Remote Companion R0.11 evaluation.** [Try it](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R011.md): your Mac can now download, upload, copy and move whole folders, and put deleted items back. If you choose, you can also let it reach all shared storage on the phone (photos, videos, downloads, documents, the SD card) without choosing each folder, only in sessions you approve on the phone; other apps' private data stays out of reach. The update keeps your pairing. [What was tested and what was not](../android-rescue-remote/companion-r03/preserved-evidence-r011/QUALIFICATION.md).

**Remote Companion R0.10 evaluation.** [Try live recovery and file management](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R010.md): from your Mac, open the phone's shared folders, preview and download files without touching the phone. To change files, your Mac asks and you tap **Allow changes** on the phone for 15, 30 or 60 minutes; then it can upload, create folders, rename, copy, move and delete to a trash folder you can restore from. Nothing is erased. The update installs over R0.9 and keeps your pairing. [What was tested and what was not](../android-rescue-remote/companion-r03/preserved-evidence-r010/QUALIFICATION.md).

**Remote Companion R0.9 evaluation.** [Try saved copies](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R09.md): your Mac keeps dated, encrypted saved copies of the authorised folders, so files can be recovered when the phone is lost, broken or switched off. A written recovery code opens them on any computer. Optionally keep a second copy on a USB drive or NAS, or keep folders continuously up to date with the free Syncthing-Fork app. Your R0.8 pairing keeps working. [What was tested and what was not](../android-rescue-remote/companion-r03/preserved-evidence-r09/QUALIFICATION.md).

**Remote Companion R0.8 evaluation.** [Try the update](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R08.md) on the same test phone; it keeps the R0.7 pairing. More network pairs can connect directly, the phone answers in about 5 minutes while charging or within seconds with the free ntfy app, and you may allow a slow encrypted fallback for small files. [What was tested and what was not](../android-rescue-remote/companion-r03/preserved-evidence-r08/QUALIFICATION.md).

**Remote Companion R0.7 evaluation.** [Try ongoing recovery](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE_R07.md) with a test phone and synthetic files. After pairing and one consent on the phone, your Mac can ask for authorised folders from anywhere the networks allow a direct connection, without touching the phone. [What was tested and what was not](../android-rescue-remote/companion-r03/preserved-evidence-r07/QUALIFICATION.md).

**Remote Companion evaluation.** [Try the separate Mac and Android test](../android-rescue-remote/companion-r03/docs/PHYSICAL_ACCEPTANCE.md) with synthetic files only. A trusted Mac can read selected folders while you have made the phone available. Pairing by itself cannot wake a damaged phone. [Check what can be recovered](../android-rescue-remote/companion-r03/preserved-evidence-r06/QUALIFICATION.md).

Use Local to copy accessible files between an authorized phone and a Mac. Start with [installation](DEPLOYMENT_CYCLE.md). Remote is a separate support prototype. A rescue only covers files Android permits you to access.

| Guide | Use it to |
|---|---|
| [System map](SYSTEM_MAP.md) | See which parts run on the Mac, phone and relay |
| [Architecture](ARCHITECTURE.md) | Follow a reviewed file copy |
| [Infrastructure](INFRASTRUCTURE.md) | Check prerequisites and responsibility |
| [Development cycle](DEVELOPMENT_CYCLE.md) | Understand the three checks and stable approval |
| [Release cycle](RELEASE_CYCLE.md) | Distinguish CI archives from published downloads |
| [Installation and recovery](DEPLOYMENT_CYCLE.md) | Install Local and recover after an interruption |
| [Commands](COMMANDS.md) | Check the Mac and inspect the launcher |

[Current record](../docs/PROJECT_STATE.md) · [Developer handoff](../docs/HANDOFF.md) · [Operating procedure](../docs/SOP.md) · [Repository](../README.md)
