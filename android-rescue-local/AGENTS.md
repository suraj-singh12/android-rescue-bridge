# Working on Android Rescue Local for macOS

## Read first

1. `docs/PROJECT_UNDERSTANDING.md` — product model, trust boundaries and current evidence state.
2. `docs/DEVELOPMENT.md` — setup, commands, test harnesses and change workflow.
3. `ARCHITECTURE.md` — implementation architecture and failure semantics.
4. `ANDROID_RESCUE_README.md` — operator installation and CLI/workspace usage.
5. `android_rescue.py` and `rescue_app/` — implementation. `android_rescue.py` remains the compatibility acquisition engine/CLI; the operator workspace is implemented in `rescue_app/`.

## Scope

This directory is an independent local authorized-ADB rescue product. It is not the parent project's relay or Android agent. Preserve compatibility with Android Rescue Remote where applicable, but do not implement remote scope here.

- Preserve owner authorization and source read/query/pull behavior. Do not add rooting, deletion, app clearing, remounting, lock/vault bypasses, credential extraction or hidden background access.
- scrcpy is optional interactive access; operator actions through it can change the phone. Do not claim the session is write-blocked or a forensic image.
- Reuse `Adb`, `StateDB`, storage registration, acquisition and report functions. Keep the product standard-library-only unless a dependency is explicitly justified.
- Maintain workspace, Auto, Selective and manual-browser workflows, cancellation handling and resumable case compatibility.
- Preserve exact remote-to-local mappings, source alias pinning and collision handling. Do not let phone paths escape the local case directory or silently overwrite distinct source files.
- Preserve pending/done/error accounting. Do not describe incomplete scans, failed exports or partial archives as complete recovery.
- Keep retrieved personal data, logs and case databases out of source control and test output. Use synthetic fixtures.

## Validation expectations

- Check Python syntax and CLI entrypoints without contacting a phone; use `bash -n android-rescue.command scripts/build_macos_app.sh` for launcher/packaging changes.
- Run `python3 -B -m unittest discover -s tests -v` in this directory before integration.
- Use `tests/stateful_adb.py` plus `scripts/run_stateful_acceptance.py` for connected-stack behavior and `scripts/run_performance_validation.py` for quantitative synthetic performance. State the simulation boundary exactly.
- Resume skips done items only after matching saved local size/SHA-256; old unverified items are recopied. Source-side comparison exists only in the bounded scope documented in `docs/SOURCE_VERIFICATION.md`; there is no byte-offset restart and no immutable-source guarantee.
- Real-device claims require authorized-device evidence. Test USB/wireless transport, permissions, interruption, terminal behavior and output integrity when affected. Never infer full-phone recoverability from mocks.
- Documentation-only changes may use the documentation/link checks rather than unrelated CI-heavy validation, but do not weaken repository CI.

## Documentation maintenance

- `ARCHITECTURE.md` is the authoritative architecture. Topic files under `docs/` should deepen, not duplicate, it.
- Update `docs/README.md` whenever a document is added or removed.
- Historical validation statements must stay dated and distinguished from current validation. Do not silently erase documented constraints; supersede them explicitly.
