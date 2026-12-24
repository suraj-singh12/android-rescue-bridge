# Android Rescue Bridge handoff

[Owner guides](../user-docs/README.md) · [Instructions](../AGENTS.md) · [Operating procedure](SOP.md) · [Project state](PROJECT_STATE.md)

## Choose the affected path

- **Local** · Start with the [component index](../android-rescue-local/docs/README.md) and [architecture](../android-rescue-local/ARCHITECTURE.md). From `android-rescue-local/`, trace the launcher to `rescue_app/webapp.py`, bundled `ui/` inside that package, then connection and operation managers. Check the phone generation and reviewed scope before following any worker.
- **Transfers** · Follow `transfer_api.py` to `transfers.py` and `transfer_worker.py`. Preserve [receipt validation and retry](../android-rescue-local/docs/TRANSFER_INTEGRITY.md). Keep [outbound](../android-rescue-local/docs/OUTBOUND.md) review and destination checks separate. The compatibility CLI and older cases depend on `android_rescue.py`.
- **Remote** · Read the [prototype architecture](../android-rescue-remote/ARCHITECTURE.md) and [validation limits](../android-rescue-remote/VALIDATION.md). Keep the Android agent, relay and Mac client outside Local packaging. Preserve visible consent, stop controls and protected transport.

To resume, compare the current stable and development trees with the [programme tracker](programme/PROGRAMME_TRACKER.md). Use the [test guide](../android-rescue-local/docs/TESTING.md) to reproduce the affected case with synthetic inputs. Never attach real paths, files, logs, journals or launch URLs to an issue.
