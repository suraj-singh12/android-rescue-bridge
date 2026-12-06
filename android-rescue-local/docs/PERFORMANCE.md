# Performance and stress validation

## Boundary and reproduction

Performance evidence is produced against the **stateful local ADB simulation**, not a physical phone or emulator. The harness drives the real loopback application, operation scheduler, terminal manager, isolated worker subprocesses and acquisition engine. Reported transfer throughput is therefore synthetic host-file copy throughput and must not be represented as USB, wireless or physical-device throughput.

Reproduce the full run:

```bash
python3 scripts/run_performance_validation.py --output /tmp/android-rescue-performance
```

Reduced regression run used by automated tests:

```bash
python3 scripts/run_performance_validation.py \
  --output /tmp/android-rescue-performance-smoke \
  --catalog-files 300 --small-files 20 --large-mib 4
```

The raw machine-readable result is `performance-results.json` in the selected output directory.

## What is measured

- shallow browsing of a bounded large catalog;
- streaming scan duration, file count, row-cap behavior and time to first result;
- many-small-files transfer duration and files/second;
- terminal input-to-visible-output latency while a transfer is active;
- single large-file synthetic throughput;
- sustained concurrent large-file throughput and scheduler queue growth;
- cancellation, post-cancellation process count and explicit retry recovery;
- peak process count, peak aggregate RSS, aggregate CPU percentage samples and final worker-process count.

## Closure full-run measurements

These measurements were collected on the inspection VM with the default harness parameters (12,000-file catalog, 100 small files, 32 MiB large files). They are reproducible synthetic measurements, not physical-device claims.

| Measurement | Result |
| --- | ---: |
| Large-catalog browse | 0.885 s for the bounded 2,000 displayed entries from a 12,000-file directory |
| Large-catalog scan | 0.196 s total; 0.138 s to first result; 12,000 files enumerated |
| Scan row memory cap | 10,000 rows retained for display while the scan counted all 12,000 files |
| Many-small-files transfer | 10.521 s for 100 files (9.51 files/s) during a concurrent scan |
| Terminal responsiveness during transfer | median 0.002 s; maximum 0.003 s over four echo round trips |
| Single 32 MiB file transfer | 0.681 s; 46.97 MiB/s synthetic |
| Three concurrent 32 MiB transfers | 1.567 s; 61.26 MiB/s aggregate synthetic |
| Scheduler queue growth | maximum 1 queued operation with scheduler limit 3 and per-device limit 2 |
| Cancellation/retry | cancellation reached `cancelled`; post-cancellation worker count was 0; explicit retry completed |
| Peak measured aggregate RSS | 82.0 MB |
| Peak measured CPU sample | 97.1% aggregate across matched processes |

## Performance defect repaired during this closure

The first large-catalog measurement exposed serial per-entry shell metadata lookups: 300 browsable rows took approximately 18.3 seconds in the simulator. Storage browsing now batches kind/size/modified metadata for up to 100 paths per shell round trip, with the previous per-entry logic retained as a fallback. The repaired 300-row measurement was approximately 0.163 seconds; the full bounded 2,000-row browse in the 12,000-file fixture was 0.896 seconds. This is an application-level measurement improvement, not a claim about a physical device.

## Interpretation limits

- The simulator copies host files and does not model ADB transport bandwidth, Android flash latency, permission denial behavior or device CPU cost.
- CPU samples use macOS `ps` percentages and are operational indicators rather than precise profiler output.
- RSS is the peak sum of matched harness/worker/simulator process samples; it is conservative but not a kernel-level per-operation allocation profile.
- Source-side verification intentionally adds shell round trips for in-scope files; see `SOURCE_VERIFICATION.md` for its own overhead measurement and controls.
