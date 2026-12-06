# Working on Android Rescue Bridge

This repository contains two independent authorized-device tools. Keep their responsibilities separate.

| Area | Responsibility | Local instructions |
| --- | --- | --- |
| `android-rescue-local/` | Standard-library macOS local rescue workspace and compatibility CLI using ordinary authorized ADB | `android-rescue-local/AGENTS.md` — authoritative for local work |
| `android-rescue-remote/` | Self-hosted remote-access bridge and Android agent prototype | `android-rescue-remote/AGENTS.md` if present |

## Non-negotiable boundaries

- Work only on ordinary, authorized ADB capabilities. Do not add lock-screen/authentication bypasses, root exploits, sandbox escape, stealth collection, credential or session-token extraction, hidden background access, internet-facing ADB exposure, or new relay capabilities to Local.
- Do not weaken device-owner authorization prompts, device identity binding, path confinement, redaction, loopback binding or per-launch token protection.
- Do not represent mock, simulator or host-filesystem results as physical-device or emulator results.
- Do not commit retrieved personal data, logs, case databases, manifests containing real user paths/content, access tokens or credentials. Tests must use synthetic fixtures.
- Preserve CLI compatibility and existing case/resume compatibility unless a migration is explicit and tested.
- Do not merge closure or development branches into `main`; `main` is the protected baseline for this programme.

## Change workflow

1. Work from the requested integration branch, normally `dev`; never directly on `main`.
2. Use one self-explanatory issue per phase/task, one independently named branch per issue, and one PR back into the requested integration branch.
3. Run the narrowest meaningful tests for the changed area, then the relevant full suite before integration. Documentation-only changes do not need CI changes; still verify links and examples locally.
4. Update user, contributor and validation documentation together when behavior changes. Do not duplicate prose across files; link to the authoritative document.
5. Keep commands copy-pasteable from the directory named in the text. Prefer standard-library Python and existing project utilities.

## Repository-wide checks before delivery

```bash
cd android-rescue-local
python3 -B -m unittest discover -s tests -v
python3 -B -m py_compile rescue_app/*.py android_rescue.py
bash -n android-rescue.command scripts/build_macos_app.sh
```

For remote-only syntax changes, use the checks documented by that project. For cross-cutting changes, state exactly which side was not exercised.
