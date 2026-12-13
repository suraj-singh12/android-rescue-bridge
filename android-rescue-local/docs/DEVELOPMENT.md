# Development guide

## Environment

Requirements on macOS:

- Python 3.9 or newer (standard library only);
- `adb` on `PATH` (Homebrew: `brew install --cask android-platform-tools`);
- optional `scrcpy` for interactive device access;
- no Python package installation step is required for the operator app. CI uses Python 3.12 on macOS and 3.13 on Linux. Browser development uses Node 22 and the locked Playwright version.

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
bash -n android-rescue.command
bash -n scripts/build_macos_app.sh
for file in rescue_app/ui/*.js scripts/*.cjs; do node --check "$file" || break; done
```

Run only affected tests while iterating, but run the full suite before integration.

## Stateful acceptance evidence

```bash
python3 scripts/run_stateful_acceptance.py --output /tmp/android-rescue-stateful-evidence
```

This launches the real workspace and worker path while substituting a stateful simulator for the `adb` executable. Read `STATEFUL_SIMULATION.md` before interpreting the result. It is not emulator or physical-device evidence.

The metadata cases execute the generated shell protocol and can use locally installed mksh and Toybox. [Issue #49 qualification](TESTING.md#issue-49-qualification)

## Desktop regression

Run from `android-rescue-local` with Node 22 and Python installed.

```bash
npm ci --ignore-scripts --no-audit --no-fund
npx --no-install playwright install chromium
npm run test:browser -- /tmp/rescue-local-browser
```

The runner starts the real application with a disposable authorized simulator and uses xterm.js backed by a host PTY. It captures desktop and compact screenshots and checks selection, review, saved bytes, receipts and keyboard navigation. Set `CHROMIUM` for an installed compatible executable or the mksh/Toybox paths in the testing guide to use those tools. [Testing guide](TESTING.md)

## Historical workspace comparison

For issue #47, compare the two actual application checkouts with the same stateful fixtures. The issue runner uses the existing PTY timing and screenshot helpers. It requires Node, Playwright, Chromium and FFmpeg for evidence capture. See [the qualification steps](TESTING.md#issue-47-qualification).

Use the original R3.1 implementation for the approved design-reference walkthrough. Install Node, Playwright, Chromium and FFmpeg separately from the application. Unpack the approved reference archive and run:

```bash
git worktree add --detach /tmp/rescue-r31-accepted bb7a8ce39b04741e6a9559e976945b33cdfd1e3b
cd /tmp/rescue-r31-accepted/android-rescue-local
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

Build a new local bundle with `./scripts/build_macos_app.sh /tmp/Android-Rescue-Local.app`. Use the [distribution qualification commands](RELEASING.md#qualify-without-publishing) for exact-commit ZIPs, extracted startup and provenance.

## Coding conventions

- Standard-library Python only unless a dependency decision is explicitly documented.
- Keep acquisition compatibility in `android_rescue.py`; workspace services belong in `rescue_app/`.
- Prefer small focused changes that follow surrounding naming and error-handling style.
- Preserve exact bytes in filenames. Do not normalize away whitespace/control characters merely because shell output is inconvenient; use delimited or positional result formats.
- Never use shell string interpolation for unquoted device paths. Use existing quoting helpers.
- Cancellation must target only the intended process group. Worker process cleanup is part of operation correctness.
- Reports must distinguish complete, partial, failed, cancelled, unavailable and unverified outcomes.
- Tests must use temporary directories and synthetic fixtures only.

## Git workflow

Use an issue branch from current `dev`, open a reviewed PR to `dev` and qualify the candidate. Stable promotion and release publication have separate owner gates. [Branch and release policy](RELEASING.md)

## Debugging pointers

- Workspace/server state: `rescue_app/webapp.py` and browser console output.
- Scheduler/journal state: `rescue_app/operations.py` plus the operation journal in the temporary workspace state directory.
- Terminal bytes/resizing: `rescue_app/terminal.py`; remember output may be incremental UTF-8 and must be decoded safely.
- Case database: `.state/rescue.sqlite3` inside an output case. Do not inspect or commit real personal cases.
- Transfer verification: `android_rescue.py` integrity tables, `.staging` directories and `docs/SOURCE_VERIFICATION.md`.

The issue #45 comparison runs both the accepted and candidate checkouts against the same synthetic fixture. See [testing](TESTING.md#issue-45-qualification) for reproduction and [terminal dependencies](TERMINAL_DEPENDENCIES.md) for vendoring. The launcher and bundled app use the vendored files through the existing `rescue_app` packaging step.
