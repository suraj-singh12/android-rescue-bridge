# Contributing

Work issue-by-issue on branches targeting `dev`; do not commit directly to `main` or `dev` in normal development. Keep scope inside authorized local Android operations.

Before opening a PR:

```bash
python3 -B -m unittest discover -s tests -v
python3 -B -m py_compile rescue_app/*.py android_rescue.py
bash -n android-rescue.command
```

Do not commit case data, logs, personal data, secrets or local databases. Preserve collision-safe mappings, truthful incomplete states and resume compatibility.
