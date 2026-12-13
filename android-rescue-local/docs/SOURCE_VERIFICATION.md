# Scoped source-side checksum verification

## Boundary

Android Rescue uses ordinary, authorized ADB shell capabilities only. When the device shell provides `sha256sum` and the shell user can read a file, the acquisition engine can compare a source digest with the copied local digest. This improves evidence quality for supported files, but it is **not immutable forensic acquisition**: Android remains live, applications may change files, permissions still apply, and time-of-check/time-of-use races cannot be eliminated completely.

## Default scope

Source verification is deliberately bounded so rescue throughput is not dominated by shell round trips:

- at most 250 files per acquisition pass;
- at most 8 MiB per file;
- only regular copied files in the storage acquisition path.

For inspection or controlled tests the scope can be changed before launch with:

```bash
export ANDROID_RESCUE_SOURCE_VERIFY_MAX_FILES=500
export ANDROID_RESCUE_SOURCE_VERIFY_MAX_BYTES=$((32*1024*1024))
```

Larger scopes are slower because each in-scope file currently requires source metadata plus pre-copy and post-copy shell digests. Files outside scope are still locally hashed and locally verified; they are not represented as source-verified.

Closure benchmark, using the stateful simulator rather than hardware: the full acceptance workflow with 20 small files took 10.17 s with the default verification scope and 9.30 s with source verification disabled (about 0.87 s / 9% synthetic overhead on this host). Physical-device cost will differ because shell latency, device storage speed and ADB transport differ.

## Status meanings

`reports/source-verification.csv` and `reports/source-verification-summary.json` use these statuses:

| Status | Meaning |
| --- | --- |
| `source-verified` | Pre-copy and post-copy source SHA-256 were identical, and the local copy SHA-256 matches that unchanged source digest. |
| `locally-verified` | The local copy SHA-256 was recorded and can be used for resume/integrity, but source-side comparison was outside the bounded scope. |
| `source-unavailable` | `sha256sum` was unavailable, the source metadata/hash was unreadable, or the device did not permit the check. |
| `source-changed` | The source digest changed between the pre-copy and post-copy checks. The copied bytes may be useful, but they are not a consistent source snapshot. |
| `verification-failed` | The unchanged source digest did not match the local copy, or local verification itself failed. Treat the copy as untrusted until recopied and verified. |

Rescue History displays the count summary for each case when available. `SUMMARY.txt` carries the same counts for CLI and worker-produced cases.

## What this does not claim

- no claim of bit-for-bit physical acquisition;
- no claim that the source was frozen or immutable;
- no bypass of Android permissions, encryption, Private Space, Secure Folder, locks or vaults;
- no guarantee for files outside the bounded scope beyond local-copy integrity;
- no protection against a malicious or compromised device/environment.

## Validation evidence

The stateful ADB simulation implements `sha256sum` and exercises the real loopback application, worker subprocesses, acquisition engine, database and report generation. In the closure validation it produced `source-verified` rows for ordinary files, whitespace-significant filenames and pinned symlink sources. This is simulation evidence only, not physical-device evidence.
