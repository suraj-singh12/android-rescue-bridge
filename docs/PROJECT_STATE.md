# Android Rescue Bridge project state

## Live tracker · Local and Remote

[Handoff](HANDOFF.md) · [SOP](SOP.md) · [System map](../user-docs/SYSTEM_MAP.md) · [Historical programme](programme/PROGRAMME_TRACKER.md)

| Work ledger | Evidence and boundary |
|---|---|
| 22 Dec 2026 · Local shipped | The v3.1.0 downloads and CLI version are recorded below. Distribution does not establish installation or transport reliability. |
| 24 Dec · Owner guides merged | [PR #80](https://github.com/suraj-singh12/android-rescue-bridge/pull/80) at `295b500f`. Local checks, browser and shell coverage and Remote syntax have different scopes. |
| Remote · prototype | The [validation log](../android-rescue-remote/VALIDATION.md) covers simulated sessions. Verify later candidates against their own build records before crediting them. |

**Settled boundary** · Keep Local independent of Remote so ordinary authorized rescue needs no hosted relay. [Workspace decision](../android-rescue-local/docs/adr/0002-loopback-operator-workspace.md) and [transfer rules](../android-rescue-local/docs/TRANSFER_INTEGRITY.md) protect private case data and resumability. Never infer remote consent from a prior local connection.

**Next by priority**

1. Operator and maintainer · Before recommending a build on a new device, run the [physical checklist](../android-rescue-local/docs/TESTING.md) on disposable files. Record exact ZIP, phone, Android and macOS versions, interrupted copy, same-device retry, verification and no overwrite. Flag any untested path.
2. Remote maintainer · Keep wider use blocked until separately authorized build and device evidence covers visible consent, stop and reconnect, and the owner accepts reliability. Record combined use only after testing both exact builds. No relay provision or publication is implied.

## 24 December 2026 · stable documentation baseline

Reviewed [main at 29bd1317](https://github.com/suraj-singh12/android-rescue-bridge/commit/29bd1317b9a107ff6219c7e7f91f37bc4a4d6847) against the committed implementation. [Local v3.1.0](https://github.com/suraj-singh12/android-rescue-bridge/releases/tag/v3.1.0) was published on 22 December from `ab2d211d83bd16ff42b8bf75740f4a88081a21b8`. The subsequent stable README and illustrations describe that build. See the [candidate record](https://github.com/suraj-singh12/android-rescue-bridge/issues/71#issuecomment-7941855433) for the extent of qualification. The CLI engine still identifies as 2.1.1. Neither an installation on a particular Mac nor device compatibility follows from publication.

The separate Remote prototype has [historical simulated checks](../android-rescue-remote/VALIDATION.md). That record leaves Android build and physical acceptance open. No combined Local and Remote device qualification is claimed. This documentation review adds no new device evidence.

[Handoff](HANDOFF.md) · [Operating procedure](SOP.md) · [Owner guides](../user-docs/README.md)
