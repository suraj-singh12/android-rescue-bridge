# Internet support for Android Rescue: feasibility package

Status: **ready for architectural review. No feature code exists or is proposed for merge.**
Written 2026-12-23 on branch `kiro/remote-r0`, based on `dev` at `7209f44f5d311475224cb8ee5754e470293ce02b`.
Scope: whether and how the macOS workspace ([Android Rescue Local](../../../android-rescue-local/README.md), v3.1.0) can support authorized Android devices over the internet, next to USB and local Wi-Fi.

This package changes no application code, test, script, workflow or release record. It adds documents and small simulated experiments only.

## Read in this order

| # | Document | Question it answers |
| --- | --- | --- |
| 1 | [Executive summary](01-EXECUTIVE_SUMMARY.md) | What do we recommend, what will it cost, what must the owner decide? |
| 2 | [Current implementation assessment](02-CURRENT_IMPLEMENTATION_ASSESSMENT.md) | What exists today in Local and Remote, what is proven, what is wrong or missing? |
| 3 | [Capability feasibility matrix](03-CAPABILITY_MATRIX.md) | Which Local capabilities can work over the internet, and which stay Local-only? |
| 4 | [Architecture options and decision record](04-ARCHITECTURE_OPTIONS.md) | Which design, and why not the others? |
| 5 | [Connectivity, infrastructure and cost](05-CONNECTIVITY_AND_COST.md) | NAT, relays, provider limits and terms, expected cost. |
| 6 | [Security threat model](06-THREAT_MODEL.md) | What can go wrong, and which control answers each threat? |
| 7 | [Product integration, journeys and lifecycle](07-PRODUCT_INTEGRATION.md) | How Internet fits the existing workspace; Mac and Android user journeys; failure handling. |
| 8 | [Development roadmap](08-ROADMAP.md) | Milestones with scope, acceptance, tests, risks and exit conditions. |
| 9 | [Physical validation plan](09-PHYSICAL_VALIDATION_PLAN.md) | The hardware and network experiments that only real devices can answer. |
| 10 | [Simulated experiments](10-EXPERIMENTS.md) | What was run here, the exact commands and the recorded results. |
| 11 | [Sources](11-SOURCES.md) | Every external URL and the date it was read. |
| 12 | [Handoff and continuation](12-HANDOFF.md) | Open decisions, next tasks, check results, PR text. Start here if you are a new engineering agent. |

**R0.1 addendum (zero-cost connectivity):** [r0.1/](r0.1/README.md). It supersedes the relay-first decision (ADR-3), O4, O12 and the paid-relay cost assessment; the R0 text is kept and marked.

Experiment scripts are in [`experiments/`](experiments/). They use only the Python standard library and `openssl`.

## Evidence labels used throughout

| Label | Meaning |
| --- | --- |
| **CODE** | Read in committed source at the cited `path:line`. Not run. |
| **TESTED** | Covered by an automated test in the repository. |
| **SIM** | Run in this package on loopback with synthetic data and mock devices. Never a physical-device or emulator result. |
| **PHYS** | Verified on a physical phone. Only Local copy workflows have any owner-reported physical evidence; see [assessment §3](02-CURRENT_IMPLEMENTATION_ASSESSMENT.md#3-what-is-implemented-tested-simulated-and-physically-verified). |
| **DOC** | Stated by an official document at a URL in [Sources](11-SOURCES.md), read on the date given there. |
| **INF** | Inference from the above. Not verified. Each INF item that matters has a test in the [physical validation plan](09-PHYSICAL_VALIDATION_PLAN.md). |

## Existing documents this package builds on (not repeated here)

- Remote: [README](../../README.md), [ARCHITECTURE](../../ARCHITECTURE.md), [VALIDATION](../../VALIDATION.md), [AGENTS](../../AGENTS.md).
- Local: [AGENTS](../../../android-rescue-local/AGENTS.md), [ARCHITECTURE](../../../android-rescue-local/ARCHITECTURE.md), [SECURITY](../../../android-rescue-local/docs/SECURITY.md), [CONNECTION](../../../android-rescue-local/docs/CONNECTION.md), [TRANSFER_INTEGRITY](../../../android-rescue-local/docs/TRANSFER_INTEGRITY.md), [OUTBOUND](../../../android-rescue-local/docs/OUTBOUND.md), [PERFORMANCE](../../../android-rescue-local/docs/PERFORMANCE.md), [RELEASING](../../../android-rescue-local/docs/RELEASING.md).
- Repository: [AGENTS](../../../AGENTS.md), [programme tracker](../../../docs/programme/PROGRAMME_TRACKER.md).
