# Working on Android Rescue Local

## Read first

1. [Architecture](ARCHITECTURE.md) and [project boundaries](docs/PROJECT_UNDERSTANDING.md).
2. [Development](docs/DEVELOPMENT.md) and [testing](docs/TESTING.md).
3. [Security](docs/SECURITY.md), [transfer contract](docs/TRANSFER_INTEGRITY.md) and the relevant topic in the [index](docs/README.md).
4. [Branch and release policy](docs/RELEASING.md) before changing versions, CI or packaging.

## Boundaries and code standards

- Local is the authorized macOS ADB workspace and compatibility CLI. Keep Remote's relay and agent separate.
- Preserve Android debugging authorization, device identity and generation, exact canonical paths and immutable scope, one-use inline approval, no-overwrite publication and receipt verification. Ordinary reviewed copies use an explicit Start copy or affirmative Mac ADB action. Keep the separate acknowledgement for incomplete coverage. Advanced starts require a single-use server review. Preserve legacy CLI arguments without ownership prompts.
- Use the standard-library acquisition engine `Adb` and `StateDB` via existing adapters. Preserve case schema and CLI compatibility. Keep scheduler, connection, terminal and transfer lifecycle ownership in their respective modules.
- Follow the current R3.1 design and reuse controls. Keep xterm.js bundled offline. Avoid unrelated refactoring and new runtime dependencies.
- Keep [outbound](docs/OUTBOUND.md) scope and worker logic shared by GUI and Mac ADB. Preserve new-only package admission and phone no-clobber checks.
- Preserve filename bytes, bounded waits and exact process-group cancellation. Distinguish complete, partial, unavailable, failed and interrupted states.
- Use disposable synthetic data. Keep device data, logs, paths, case databases, tokens and credentials outside Git and CI. scrcpy interaction can change the phone.

## Change and validation workflow

- Verify live `dev`, then use one issue branch and reviewed PR to `dev`. Promotion to stable `main` and release publication require separate explicit owner authorization.
- Run focused tests and the full Local suite. Keep the executable mksh/Toybox metadata regression for reviewed transfers, including the unchanged large file, and the desktop workflow regression for UI changes.
- Validate Python, JavaScript and each launcher. Exercise extracted archives for packaging changes. Required CI and reproducible commands are in the testing and release guides.
- Record the exact SHA, environment and evidence class. Report Android transport, native macOS behavior and OEM permissions only from authorized physical evidence.
- Update the authoritative topic contract and the documentation index. Preserve dated historical evidence and keep new qualification results tied to their candidate.
