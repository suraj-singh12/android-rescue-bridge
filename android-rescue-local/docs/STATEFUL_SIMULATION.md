# Stateful ADB simulation validation

## Boundary

`tests/stateful_adb.py` is a **local stateful ADB simulator**, not an Android emulator and not physical-device evidence. It implements the ordinary ADB command surface Android Rescue uses (`devices`, verified shell round-trips, storage enumeration, pull and interactive shell) against a host-directory fixture. It does **not** validate USB/wireless transport, Android permission enforcement, real device identity hardware, source immutability, OEM shell behavior or physical throughput.

The simulator exists because the inspection environment has `adb` but no Android SDK emulator or system images and no attached Android device. It is used to exercise the real loopback application, connection manager, scheduler, isolated worker subprocesses, storage services, terminals, persistence and reports end to end rather than only isolated mocked functions.

## Reproducible acceptance run

From `android-rescue-local`:

```bash
python3 scripts/run_stateful_acceptance.py --output /tmp/android-rescue-stateful-evidence
```

For a shorter regression smoke:

```bash
python3 scripts/run_stateful_acceptance.py --output /tmp/android-rescue-stateful-evidence --small-files 12
```

The harness writes:

- `stateful-acceptance.json` — consolidated pass/fail evidence;
- `stateful-transcript.jsonl` — ordered workflow transcript.

## Covered workflows

- initial and repeat verified connection;
- storage root discovery and directory browsing;
- scan/search source catalog generation;
- concurrent scan and targeted transfer submission;
- specific file and folder fetches;
- copied-data SHA-256 comparison against the simulated source;
- multiple independent interactive terminal sessions and navigation;
- terminal interruption/closure;
- controlled simulated disconnection and same-identity reconnection;
- retry/resume semantics at file level;
- truthful failure for a path outside readable roots;
- Rescue History, reports and local hash-manifest state.

## Interpretation rules

A pass means the application logic correctly exercised the simulated ordinary-ADB contract. It does not mean physical-device acceptance is complete. Hardware-dependent validation remains listed in the final owner checklist.
