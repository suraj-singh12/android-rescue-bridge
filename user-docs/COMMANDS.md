# Android Rescue Bridge · commands

[Owner guide](README.md) · [Project state](../docs/PROJECT_STATE.md)

| Command | Purpose |
|---|---|
| `python3 --version` | Check Python |
| `adb version` | Check Platform Tools |
| `git rev-parse HEAD` | Identify the source checkout |

In Downloads with one v3.1.0 ZIP, compare the result to its line in `SHA256SUMS.txt` before opening it.

```bash
cd ~/Downloads
shasum -a 256 android-rescue-local-3.1.0-*.zip
```

From the repository root, inspect CLI help and run the synthetic Local suite.

```bash
cd android-rescue-local
./android-rescue.command --cli --help
python3 -B -m unittest discover -s tests -v
```

[Operator guide](../android-rescue-local/docs/USER_GUIDE.md) · [Development](../android-rescue-local/docs/DEVELOPMENT.md)
