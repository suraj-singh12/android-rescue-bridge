# Android Rescue Remote — R0.3 delivery

This is the Android Companion prototype and transport qualification. It stops at the prototype acceptance gate, before Local integration.

> **Evidence class: simulation and host builds.** No phone, emulator, Mac or Cloudflare deployment was used. No accounts were created and nothing was spent.

| Path | Contents |
|---|---|
| `HANDOFF.md` | Codex handoff: state, numbers, defects, gates, next steps |
| `apk/` | Installable APKs, SHA256SUMS, apksigner/aapt2 verification, TEST-ONLY signing key with its README |
| `desktop/` | `arr-desktop` for macOS arm64/amd64, Linux and Windows, with SHA256SUMS |
| `source/` | `android-rescue-remote/companion-r03/`: Go core, Android app, relay v0.3, transport bench, spec, docs. Start with `source/README.md`. |
| `evidence/` | Raw JSONL and logs: qualification suites, transport comparison, relay tests, Android reports, demo, builds, integration check |
| `integration/` | Baseline, patches 0001 (R0.2) and 0002 (R0.3), checksums, apply instructions |

Key documents:
- `source/docs/TRANSPORT_SELECTION.md` (final transport recommendation)
- `source/docs/ARCHITECTURE.md`
- `source/docs/THREAT_MODEL.md`
- `source/docs/ROADMAP.md`
- `source/docs/PHYSICAL_ACCEPTANCE.md`
- `source/docs/TEST_REPORT.md`
- `source/relay-worker/docs/TERMS_REVIEW.md`
