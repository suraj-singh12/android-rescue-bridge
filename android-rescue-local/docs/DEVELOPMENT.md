# Development guide

## Environment

Requirements on macOS:

- Python 3.9 or newer (standard library only);
- `adb` on `PATH` (Homebrew: `brew install --cask android-platform-tools`);
- optional `scrcpy` for interactive device access;
- no Python package installation step is required.

From the repository root:

```bash
cd android-rescue-local
python3 --version
adb version
```

## Layout

| Path | Role |
| --- | --- |
| `android_rescue.py` | Compatibility CLI and acquisition engine |
| `rescue_app/` | Loopback workspace, connection manager, operation scheduler, storage services, terminals and worker management |
| `tests/` | Unit, integration and stateful acceptance regression tests |
| `tests/stateful_adb.py` | Host-backed stateful ADB simulator used by integration evidence |
| `scripts/run_stateful_acceptance.py` | End-to-end stateful application acceptance harness |
| `scripts/run_performance_validation.py` | Quantitative synthetic performance/stress harness |
| `scripts/build_macos_app.sh` | Unsigned macOS app-bundle build |
| `docs/` | Operator, architecture-detail, validation and audit documentation |

## Run the workspace

```bash
cd android-rescue-local
./android-rescue.command
```

The launcher opens a random loopback URL containing a per-launch token. Do not publish or share that URL. To exercise the compatibility CLI:

```bash
python3 android_rescue.py --help
python3 android_rescue.py --version
```

## Routine checks

Run all local regression tests:

```bash
python3 -B -m unittest discover -s tests -v
```

Run syntax and launcher checks:

```bash
python3 -B -m py_compile rescue_app/*.py android_rescue.py
bash -n android-rescue.command scripts/build_macos_app.sh
```

Run only affected tests while iterating, but run the full suite before integration.

## Stateful acceptance evidence

```bash
python3 scripts/run_stateful_acceptance.py --output /tmp/android-rescue-stateful-evidence
```

This launches the real workspace and worker path while substituting a stateful simulator for the `adb` executable. Read `STATEFUL_SIMULATION.md` before interpreting the result. It is not emulator or physical-device evidence.

The metadata cases execute the generated shell protocol and can use locally installed mksh and Toybox. [Issue #49 qualification](TESTING.md#issue-49-qualification)

## Workspace comparison

For issue #47, compare the two actual application checkouts with the same stateful fixtures. The issue runner uses the existing PTY timing and screenshot helpers. It requires Node, Playwright, Chromium and FFmpeg for evidence capture. See [the qualification steps](TESTING.md#issue-47-qualification).

From `android-rescue-local`, use an environment with Node, Playwright, Chromium and FFmpeg available separately from the application. Unpack the approved R3.1 archive and run:

```bash
node scripts/run_workspace_browser.cjs /path/to/Android-Rescue-Local-R3.1/index.html /tmp/rescue-workspace-review
```

The script opens the reference HTML as supplied and launches the actual loopback application with the existing stateful ADB fixture in a disposable home. It writes screenshots and results at 1280×800 and 800×800. Set `CHROMIUM` to a different installed Chromium path. Set `RECORD_WORKSPACE=0` if FFmpeg is unavailable. The launcher and installed application require no browser testing packages.

## Performance evidence

Reduced development check:

```bash
python3 scripts/run_performance_validation.py \
  --output /tmp/android-rescue-perf-small \
  --catalog-files 300 --small-files 20 --large-mib 4
```

Full documented stress profile:

```bash
python3 scripts/run_performance_validation.py --output /tmp/android-rescue-perf
```

The harness writes `performance-results.json` and a log. Interpret results using `PERFORMANCE.md`; host-backed throughput is synthetic.

## Packaging check

```bash
./scripts/build_macos_app.sh /tmp/android-rescue-app-build
```

The bundle is unsigned and unnotarized. Do not claim store/distribution readiness.

## Coding conventions

- Standard-library Python only unless a dependency decision is explicitly documented.
- Keep acquisition compatibility in `android_rescue.py`; workspace services belong in `rescue_app/`.
- Prefer small focused changes that follow surrounding naming and error-handling style.
- Preserve exact bytes in filenames. Do not normalize away whitespace/control characters merely because shell output is inconvenient; use delimited or positional result formats.
- Never use shell string interpolation for unquoted device paths. Use existing quoting helpers.
- Cancellation must target only the intended process group. Worker process cleanup is part of operation correctness.
- Reports must distinguish complete, partial, failed, cancelled, unavailable and unverified outcomes.
- Tests must use temporary directories and synthetic fixtures only.

## Git workflow for this closure programme

1. Start from the latest `origin/dev`.
2. Use one issue-specific branch for each issue.
3. Implement, test and inspect the running behavior where applicable.
4. Open a PR targeting `dev`, resolve substantive review findings and merge only after required checks pass.
5. Never target or merge into `main` in this programme.

## Debugging pointers

- Workspace/server state: `rescue_app/webapp.py` and browser console output.
- Scheduler/journal state: `rescue_app/operations.py` plus the operation journal in the temporary workspace state directory.
- Terminal bytes/resizing: `rescue_app/terminal.py`; remember output may be incremental UTF-8 and must be decoded safely.
- Case database: `.state/rescue.sqlite3` inside an output case. Do not inspect or commit real personal cases.
- Transfer verification: `android_rescue.py` integrity tables, `.staging` directories and `docs/SOURCE_VERIFICATION.md`.

The issue #45 comparison runs both the accepted and candidate checkouts against the same synthetic fixture. See [testing](TESTING.md#issue-45-qualification) for reproduction and [terminal dependencies](TERMINAL_DEPENDENCIES.md) for vendoring. The launcher and bundled app use the vendored files through the existing `rescue_app` packaging step.
