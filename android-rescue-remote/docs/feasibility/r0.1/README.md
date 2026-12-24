# R0.1: zero-cost connectivity feasibility addendum

Status: **ready for the R0.1 architecture review gate. No product code.**
Written 2026-12-23 on branch `kiro/remote-r0.1`, from `kiro/remote-r0` (`3f1788a`). Extends the [R0 package](../README.md); R0 evidence is preserved.

New owner rule: infrastructure budget is zero, no card, no trial, no overage, no SentriFace infrastructure.

| # | Document | Content |
| --- | --- | --- |
| 1 | [Addendum](01-ADDENDUM.md) | Answers, recommended architecture, ranking, zero-cost fallback verdict, restricted operating model, risks |
| 2 | [Comparison matrix](02-COMPARISON_MATRIX.md) | Every candidate: licence, platforms, NAT, quotas, billing, failure at quota |
| 3 | [Pairing and transport](03-PAIRING_AND_TRANSPORT.md) | Ten pairing vs TLS mismatches and the corrected flow |
| 4 | [Decision records](04-DECISION_RECORDS.md) | ADR-3b, O4 and O12 revised, O15 to O18 |
| 5 | [Evidence](05-EVIDENCE.md) | Experiments X1 to X4, what is and is not proven |
| 6 | [Sources](06-SOURCES.md) | URLs and dates read |
| 7 | [Handoff](07-HANDOFF.md) | Gates, next tasks, ZIP command |

Experiments: [`experiments/`](experiments/), results in [`experiments/results/`](experiments/results/).

Evidence labels are the R0 labels (CODE, SIM, DOC, INF, PHYS) plus **NET**: a small probe from one Mac to a public service. No PHYS evidence exists in R0.1.

## Revised R0 files

[ADR-3](../04-ARCHITECTURE_OPTIONS.md#adr-3-relay-first-direct-paths-later), [cost](../05-CONNECTIVITY_AND_COST.md), [threat model](../06-THREAT_MODEL.md#r01-additions-t23-to-t30), [roadmap](../08-ROADMAP.md#r01-revisions), [validation plan](../09-PHYSICAL_VALIDATION_PLAN.md#r01-additions-p-c-group), [handoff O4 and O12](../12-HANDOFF.md#open-decisions).
