# Testing and validation

This document defines how Android Rescue Local is validated and how evidence must be labelled. It is the authoritative testing guide; historical notes in other documents do not supersede it.

## Evidence labels

| Label | Permitted claim |
| --- | --- |
| Unit/synthetic | Code behavior against local fixtures only |
| Stateful simulator | Complete local application stack exercised through a host-backed simulated ordinary-ADB command surface |
| Emulator | Android emulator behavior, qualified separately when available |
| Physical device | Authorized real-device behavior; the only valid evidence for transport, hardware throughput, Android permission prompts and OEM behavior |

Never present unit, synthetic or stateful simulator results as emulator or physical-device results.

## Fast local regression suite

From `android-rescue-local`:

```bash
python3 -B -m unittest discover -s tests -v
```

The suite includes:

- connection parsing, shell-round-trip verification, multiple-device selection, unauthorized state, wireless endpoint verification, identity mismatch and redacted diagnostics;
- operation scheduling, bounded concurrency, cancellation isolation, subprocess output backpressure, crash/interruption journal restoration and manual retry;
- terminal lifecycle, independent sessions, Ctrl-C isolation, scrollback/history/search, resize support, UTF-8 incremental decoding and ANSI sanitization;
- workspace UI regression markers, humanized errors, storage navigation confinement, scan batching/cancellation and terminal controls;
- storage shallow listing metadata and batched metadata fallback;
- acquisition registration, exact path mapping, collisions, copy retries, local verified resume, archive truncation/interruption, provider failure reporting and final manifest consistency;
- SQLite migration for verification columns;
- bounded source checksum verification statuses and retry behavior after verification failure;
- stateful full-stack acceptance smoke and device-identity refusal before worker start;
- reduced stateful performance harness regression.

## Syntax and packaging checks

```bash
python3 -B -m py_compile rescue_app/*.py android_rescue.py
bash -n android-rescue.command
bash -n scripts/build_macos_app.sh
./scripts/build_macos_app.sh /tmp/Android-Rescue-Local.app
```

The resulting bundle is unsigned/unnotarized. A successful build is packaging evidence only, not distribution or Gatekeeper acceptance evidence.

## Stateful full-stack acceptance

```bash
python3 scripts/run_stateful_acceptance.py --output /tmp/android-rescue-stateful-evidence
```

The harness launches the real loopback workspace and acquisition worker path while putting the stateful simulated `adb` executable first in `PATH`. It covers initial/repeat verified connection, storage browsing, scanning/searching, concurrent scans/transfers, targeted file/folder fetch, independent terminals, interruption/closure, navigation during operations, disconnection/reconnection, retry/resume, copied-data checks, reports, Rescue History and successful/unsuccessful workflows.

For D7.1 the transcript records `terminal-isolation` and `automatic-reconnect`. The harness drives a real local workspace and genuine host PTYs against the synthetic ADB executable. It requires a verified generation change without Refresh, stale input/resize/interrupt rejection, retained transcripts, explicit fresh-shell startup, and an interrupted concurrent acquisition. The fixture holds a transfer open so the manager’s loss handling is observable. It does not reproduce physical USB or Wi-Fi interruption.

Read `STATEFUL_SIMULATION.md` for the exact boundary. The simulator uses the host filesystem and does not test USB/wireless transport, Android authorization UX, real permissions, OEM shell behavior, source immutability or physical throughput.

## Quantitative performance validation

Reduced smoke used in regression tests:

```bash
python3 scripts/run_performance_validation.py \
  --output /tmp/android-rescue-perf-small \
  --catalog-files 300 --small-files 20 --large-mib 4
```

Full synthetic profile:

```bash
python3 scripts/run_performance_validation.py --output /tmp/android-rescue-perf
```

Measured dimensions include scan duration/time-to-first-result, large-directory browsing, many-small-file and large-file transfer throughput, sustained/concurrent jobs, cancellation cleanup, queue behavior, peak memory/CPU sampling, worker-process cleanup and terminal responsiveness during transfer. Recorded results and interpretation limits are in `PERFORMANCE.md`. All throughput there is synthetic host-backed throughput.

## Controlled failure injection and security checks

The test suite and harness intentionally exercise:

- unauthorized device rows and shell verification failure;
- wrong-device identity before worker start;
- simulated transport close/reconnect of the same identity;
- scan cancellation and outside-root targeted fetch failure;
- symlink alias pinning, same-root symlinked sources and outside-root symlink rejection;
- whitespace-significant and control-character filenames;
- corrupt local copies, missing files, legacy unverified rows and checksum mismatch;
- interrupted archive payloads and stale manifests;
- terminal interruption/closure without cross-session cancellation;
- loopback host/origin constraints and token protection regression markers.

The workspace must remain bound to loopback, require the per-launch token and reject non-loopback Host/Origin use. Do not expose ADB through a network relay in this product.

## Database and migration checks

Tests cover additive verification-column migration, case-state reopening, pending/done/error accounting, operation journal restoration and completion-state truthfulness. When changing schema, include migration coverage using a legacy database fixture and preserve existing case compatibility.

## Packaging/installation checks

CI builds both ZIPs from the exact commit, checks ZIP members, modes, source hashes and vendored assets, and starts both extracted launchers against a disposable fixture. A physical installation check on a clean macOS user account remains part of owner acceptance because the inspection environment cannot prove Gatekeeper, Homebrew or first-run behavior universally.

## Physical-device owner checklist

Physical validation must be performed by the owner with an authorized device and labelled separately. Minimum checklist:

1. Confirm `adb devices -l` shows the intended device and Android authorization is approved.
2. Connect by USB; repeat by wireless debugging if in scope.
3. Verify device identity in the workspace and test explicit selection with only one device attached.
4. Browse a small known directory; compare names, sizes and modified times manually.
5. Scan a small test tree; cancel a scan once and confirm it is reported partial.
6. Fetch one small file, one folder and one deliberately unavailable path; verify content, reports and failure visibility.
7. Start a larger transfer and use a terminal concurrently; interrupt only the terminal command.
8. Open a second terminal, navigate in the UI, close one terminal and confirm the other survives.
9. Disconnect/reconnect the same device and confirm reconnection state; do not substitute another device.
10. Interrupt a transfer, resume it and verify completed files are skipped while corrupt/missing files are recopied.
11. Review Rescue History, source-verification statuses and failure reports.
12. Measure physical throughput separately; do not reuse synthetic performance numbers.
13. Test shutdown/restart behavior and confirm no orphan worker processes remain after controlled cancellation.
14. Test the packaged `.command` bundle from a clean user-facing install location.

Record date, device model, Android version/build, transport, host macOS version, candidate commit SHA and command/log artifacts for every physical run.

## Reviewed transfer regression

The stateful harness exercises the real loopback server, operation manager and worker with simulated ordinary ADB. A three-file copy holds after two committed receipts when the simulator writes the first 262,144 bytes of the third staged pull. Unplug interrupts that live child. The normal recovery must save three unique files with one copied and two reused in attempt two. The corrupted recovery must save three with two copied and one reused, preserve attempt one across application restart, refuse another verified phone, and retain the corrupted destination bytes separately. Both checks compare actual file bytes, receipt size, SHA-256 and inode, and prove that a file added after review was excluded from the immutable scope.

Focused tests cover staged publication crash windows, unrelated same-byte files, destination moves, symlinks and races, durable exact reservations, fixed Mac grammar and stale queued scans. Stateful checks also exercise partial preflight, immutable review, durable source-change failures, exact Mac pull and independent tab cancellation, and D7.1 shell isolation.

For future physical regression checks on authorized Android and macOS hardware, retest USB and local Wi-Fi loss and same-phone identity, refuse a different phone, verify both three-file recovery counts and on-disk hashes, confirm Finder reveal and no-clobber publication on a supported local filesystem, and repeat Phone Shell input and Ctrl+C isolation during a concurrent copy.

## Current CI and desktop workflow

On macOS 15, CI runs the complete Local unittest suite under Python 3.12, checks CLI entrypoints, and builds and starts the extracted distribution. On Ubuntu 24.04, it uses Python 3.13, pinned mksh R59c and Toybox 0.8.9 for full-stack acceptance and Node 22 with locked Playwright for the desktop browser. Ubuntu also runs the existing Remote syntax checks. Exact OS, architecture and tool versions are in CI logs and build provenance. Required names and release propagation are in the [release policy](RELEASING.md#repository-settings-for-the-owner).

The [desktop runner](DEVELOPMENT.md#desktop-regression) checks all, none and mixed selection with the keyboard, folder and page selection, no rescan, Basic/Power and xterm.js continuity, exact review admission, and inline Mac ADB cancellation and copy. It checks switch placement beside Review selection and inline View selected in Rescue and Files, including cross-folder selection, filtering, path copying, removal and return navigation. It verifies bytes, local SHA-256 receipts and phone comparison against synthetic files, including the 23,131,228-byte issue #49 fixture. See the CI browser artifact for desktop and compact screenshots and its recorded commit.

The owner reported successful physical copying after #49 and later confirmed physical testing and product acceptance for v3.0.0. The closure record distinguishes owner acceptance from individual physical results that were not supplied. [Physical acceptance record](https://github.com/suraj-singh12/android-rescue-bridge/issues/38) · [Stable CI](https://github.com/suraj-singh12/android-rescue-bridge/actions/runs/49147983391) · [Release qualification](https://github.com/suraj-singh12/android-rescue-bridge/actions/runs/49148340746)

## Historical R3.1 workspace validation

The browser comparison exercises the real loopback application and synthetic ADB at 1280×800 and 800×800. Verify the approved reference archive before running the comparison in [the development guide](DEVELOPMENT.md#historical-workspace-comparison). The browser scenarios cover USB approval, multi-device selection, synthetic local Wi-Fi pairing, exact and category review, selection and focus, shell input across modes, Mac ADB receipts and collision refusals, and same-phone recovery with normal and corrupted saved copies. The stateful and browser harnesses check bytes and durable receipts in their temporary output directories.

Physical acceptance remains with the owner under #38. On macOS/Safari and a supported local destination, connect an authorized Android device by USB and local Wi-Fi. Check approval and identity, use a live Phone Shell and switch modes mid-command, then pull an exact file and reveal it in Finder. Interrupt a three-file copy after two commits, refuse another phone, reconnect the original, open a fresh shell and explicitly resume. Verify the final bytes and receipt totals for normal recovery and a deliberately corrupted synthetic saved copy.

## Issue #45 qualification

From `android-rescue-local/`, run the Local suite, launcher and Python syntax checks, and the standalone [stateful acceptance](#stateful-full-stack-acceptance) before the browser comparison. For the comparison, use a clean worktree at the accepted integration commit and the local Playwright/Chromium test tooling. The same fixture launches both checkouts and uses a genuine interactive host Bash under the authorized synthetic ADB transport.

```bash
git worktree add --detach /tmp/rescue-issue45-baseline d78b329c82dfde0ae37677482d91f3b3773c97d8
node scripts/run_issue45_browser.cjs /tmp/rescue-issue45-baseline/android-rescue-local /tmp/rescue-issue45-browser
```

Set `CHROMIUM` if using an installed browser with a non-default executable path. The output includes PNG comparisons, time-stamped recording frames and JSON measurements. The comparison asserts native screen and cursor behavior, late document matches, partial coverage acknowledgement, compact geometry and cancellation of a live enumeration child. The previous prototype comparison remains historical and is reproducible from the accepted worktree using the R3.1 archive. See the PR evidence for environment details, metrics and limitations.

### Guided owner retest for issue #38

Use the PR candidate and an authorized Mac and phone. Record macOS, browser, platform-tools, phone model and Android version. Keep test files in a disposable readable folder and redact serials, identifiers and real paths from any shared evidence.

1. Verify the same phone by USB. Compare ordinary Mac Terminal `adb shell` with Phone Shell on the same transport. Record the first prompt and comparable echo samples at idle and while reviewing a large directory and copying a disposable file. Note the last successful layer if the original stall recurs.
2. Edit the middle of a line, use arrow keys and Backspace/Delete, try completion and history, paste multiline Unicode, resize the drawer and Power window, and interrupt a foreground command with Ctrl+C. Leave text unsubmitted while switching views, then confirm the phone executes it only on Enter. Check a second shell's working directory and scrollback.
3. Put known Audio and Documents fixtures in nested folders, with unrelated files alongside them. Discover one category and compare the folder counts and known bytes to your fixture inventory. Select across folders, switch modes and reopen the drawer. Review only your picks, including an uppercase extension and a long Unicode name. Cancel discovery once during enumeration, then run it again. Check the incomplete coverage message against a known permission boundary.
4. Open the exact list, exclusions and coverage at 1280×800, 800×800 and a compact window around 660×600. Confirm the selected phone, destination, any incomplete coverage acknowledgement and copy actions stay reachable while the drawer is open. Repeat shell and scan operations over normal Android wireless debugging when available.
5. Copy three known files into a fresh case. Unplug during the third actual pull after two receipts, reconnect the same phone, then choose Resume copy. Confirm three unique files saved, one copied and two reused in attempt two. Repeat in another case after changing one saved file without changing its size. Expect three unique files, two copied and one reused, with the changed bytes retained separately. Compare final bytes, SHA-256 receipts and both attempts. Confirm a different phone cannot resume and verify Open in Finder on the registered case.
6. Open a Mac ADB tab and authorize an exact-file pull into a disposable existing directory. Try Enter to cancel, then start another pull with `yes`. Read the saved path, local SHA-256 and phone comparison in the tab. Confirm collision refusal and Ctrl+C isolation while a second tab is active. Check Safari behavior and the ordinary macOS permissions relevant to Finder and the directory.

## Issue #47 qualification

Use the accepted integrated `dev` tree as the left-hand reference. The test launches two real Local loopback applications. The ADB simulator supplies authorized storage rooted in disposable host files and a host Bash PTY. It verifies copied bytes and receipts directly. It cannot establish Android hardware behavior.

From `android-rescue-local` in the candidate checkout, with Playwright, FFmpeg and Chromium available:

```bash
git worktree add --detach /tmp/rescue-issue47-base 0d4d0e38931512d465ef284973e635647e2cdee8
CHROMIUM=/usr/bin/chromium node scripts/run_issue47_browser.cjs \
  /tmp/rescue-issue47-base/android-rescue-local /tmp/rescue-issue47-review
```

The runner compares 1280×800 and 800×800 walkthroughs, snapshots compact 660×600 states, asserts catalog and approval lifecycle boundaries, and samples key echo, command echo and mode actions using the issue #45 helpers. `issue47-results.json` records the test and measurement boundaries. `RECORD_WORKSPACE=0` skips video for iteration. Keep real phone data out of fixtures and captures.

Run `tests/test_catalog.py` for folder ranges, counts, paging, unknown sizes and revision invalidation. Run the [standalone stateful acceptance](#stateful-full-stack-acceptance) to check normal and corrupt saved-file recovery, actual bytes, SHA-256 receipts, explicit same-phone resume, wrong-phone refusal and durable attempt history. The macOS and Ubuntu PR checks remain required. Hardware, native Finder, Safari and USB/Wi-Fi retests remain in #38.

## Issue #49 qualification

The baseline `9f8b661d526e0f357cbfe2586e78528bbf2d0f32` produced the reported malformed review on an unchanged 23,131,228-byte fixture using Toybox 0.8.9 and mksh R59. Toybox emitted the expected `size|mtime` record. Run the baseline shell expansions with mksh to reproduce the field split.

```sh
mksh -c '
  v="23131228|2026-12-12 22:49:19.775999947 +0530"
  printf "size=<%s> mtime=<%s>\n" "${v%%|*}" "${v#*|}"
'
# size=<> mtime=<23131228|2026-12-12 22:49:19.775999947 +0530>
```

The baseline size fallback filled the empty size, leaving the size prefix in the reviewed time. The worker read the correct time with `stat -c %y` and returned “Size or modification time differs from the reviewed file.”

From `android-rescue-local`, run standalone acceptance. The default runs the generated shell body with `/bin/sh` and Android-format fixture `stat` output. Set the optional paths below to run the same cases with local mksh and Toybox.

```bash
ANDROID_RESCUE_TEST_SHELL="$(command -v mksh)" \
ANDROID_RESCUE_TEST_TOYBOX="$(command -v toybox)" \
python3 -B scripts/run_stateful_acceptance.py --output /tmp/rescue-issue49
```

The standalone and desktop browser checks exercise the same size and nanosecond timestamp, the actual saved bytes and the SHA-256 receipt. Standalone acceptance also checks bounded small-file phone comparison, metadata failures, source mutation during and before copying, and refusal to resume a malformed approval. The browser qualification above includes Basic and inline Mac ADB copies of the large fixture at 1280×800. Use `SKIP_MEASURE=1 RECORD_WORKSPACE=0` to focus that runner on behavior. These checks use disposable host files.

### Physical retest

1. Connect the same authorized phone. In Basic, freshly discover or select the unchanged file larger than 8 MiB from the original failure. Approve the copy into a fresh case.
2. Open an authorized Mac ADB tab. Enter `pull "/sdcard/path/to/file" "/absolute/empty-folder/"` for the same phone file and answer `yes`.
3. Check both Transfers receipts and the actual saved files. Confirm the sizes match the phone and compare SHA-256 with `shasum -a 256` on each saved file and `sha256sum` on the phone. The receipt should report the large file outside the default phone comparison scope. Copy a small file as well and confirm “Matched against phone” when Android supplies the digest.

The owner reported successful copying after #49. Complete the remaining physical gates before release. [Issue #49](https://github.com/suraj-singh12/android-rescue-bridge/issues/49)

Record any unreproduced symptom as “Not reproduced in this environment.” Keep [issue #38](https://github.com/suraj-singh12/android-rescue-bridge/issues/38) open until the owner completes physical acceptance.

## Issue 63 qualification

The existing npm browser command also runs scripts/check_tools.cjs against the real server and disposable stateful ADB. It checks the advanced routes and worker files, mismatch detection, settings, diagnostics, review rejection and responsive screenshots. The simulated scrcpy helper tests process supervision only. See the [matrix and physical checklist](ACCEPTANCE_63.md).

## Outbound qualification

The standard browser command includes scripts/check_outbound.cjs against the loopback server and stateful ADB. scripts/check_share.cjs covers the Share workspace: connection states, selection, destination browsing, names in use, large folders, navigation and reload during a send, cancellation and double submission. Its screenshots are taken at 1440×900, 1280×800, 800×800 and 660×600. At each size scripts/share_page.cjs measures every row and fails when a wrapped name holds under half of its row or a row control is out of position. It checks actual synthetic phone files, simulated package state, cancellation, interruption and one-use admission. tests/synthetic_apk.py emits unsigned binary XML containers. These cannot qualify Android package signing or installation. See [physical checks and evidence](ACCEPTANCE_67.md).

scripts/check_send_recovery.cjs follows it in the same command. It sends a mixed folder selection, drops the simulated transport during and after a write, retries on the returning phone and checks the result banner, Terminal tab close controls and dialog geometry at three window sizes. See the [acceptance record](ACCEPTANCE_69.md).
