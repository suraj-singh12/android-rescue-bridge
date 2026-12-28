# Android Rescue Companion · R0.5 evidence

**26 December 2026 · Host qualification complete with relay rerun caveats. Owner visual review and G1 physical acceptance pending.** [PR #84](https://github.com/suraj-singh12/android-rescue-bridge/pull/84) targets `experimental/rescue-remote`. The [live tracker](../../../docs/programme/PROGRAMME_TRACKER.md) records subsequent work.

[![Six Android renders showing setup, invitation, consent, sharing and Stop](gallery/overview.jpg)](gallery/README.md)

| Review | Evidence |
| --- | --- |
| How the app looks | [Browse all 95 original PNGs and five contact sheets](gallery/README.md) |
| Why the screens changed | [Design system, decisions and contrast checks](DESIGN.md) |
| What passed and failed | [Android, Go and local relay results by case and run](QUALIFICATION.md) |
| What was built | [Source revision, toolchain, retries and delivery digests](PROVENANCE.md) |
| What the owner should check | [Visual checklist and Mac procedure](PHYSICAL_ACCEPTANCE.md) |
| How to resume | [Repository handoff](../../../docs/HANDOFF.md) and [original engineering handoff](../docs/HANDOFF_R05.md) |

## Limits and next decisions

* **Owner review** — Record approval or named issues by screen and configuration. The gallery uses synthetic fixtures in Robolectric. There was no emulator, physical phone, Mac run, recording or live device walkthrough.
* **G1** — The owner runs the private kit over the same Wi-Fi with synthetic files. Record the outcome of each applicable check, the device and OS, build digest and remaining failures in a new dated record. No physical transfer, system UI, screen reader or hardware recovery claim follows from these renders.
* **Engineering** — All 49 Android tests passed per variant. The initial relay suite passed 18/25. Every failed case later passed in smaller runs. Investigate local relay isolation and timing before relying on concurrent results.
* **G2–G4** — The owner and operator still need terms clearance, resolution of duration metering SR-14 before account creation, an approved free account and real quota validation. Keep deployment disabled. See the [roadmap](../docs/ROADMAP.md), [security review](../docs/SECURITY_REVIEW_R04.md) and [terms record](../relay-worker/docs/TERMS_REVIEW.md). No merge, publication, installation or deployment is recorded here.

## Verify this snapshot

From this directory run `sha256sum -c SHA256SUMS` on Linux or `shasum -a 256 -c SHA256SUMS` on macOS. The [manifest](SHA256SUMS) covers every file in this directory except itself. Original delivery checksums identify separate artifacts. No private kit, keys, signed apps, executables, raw logs or build caches are needed to read this evidence.

Historical evidence stays in place. See [R0 and R0.1](../../docs/feasibility/PRESERVATION.md), [R0.2](../../connectivity-r02/preserved-evidence/HANDOFF.md), [R0.3](../preserved-evidence/HANDOFF.md) and [R0.4](../preserved-evidence-r04/PRESERVATION.md). The [archived R0.4 acceptance guide](../preserved-evidence-r04/ACCEPTANCE-README.md) records the earlier procedure.
