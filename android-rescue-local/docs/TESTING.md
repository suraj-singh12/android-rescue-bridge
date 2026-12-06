# Testing

Run all local checks from `android-rescue-local`:

```bash
python3 -B -m unittest discover -s tests -v
python3 -B -m py_compile rescue_app/*.py android_rescue.py
bash -n android-rescue.command scripts/build_macos_app.sh
```

The tests use synthetic ADB fixtures and do not contact a physical phone. They cover connection state, operation lifecycle, cancellation, retry, journal recovery, terminal behavior, storage parsing/navigation, acquisition state, collision handling and workspace UI regression markers.

Physical-device validation requires an authorized device and must be labelled as such. Emulator or mock evidence must never be represented as physical-device evidence.


## Performance validation

```bash
python3 scripts/run_performance_validation.py --output /tmp/android-rescue-performance
```

This is stateful simulator evidence only. See `PERFORMANCE.md` for measurements and interpretation limits.
