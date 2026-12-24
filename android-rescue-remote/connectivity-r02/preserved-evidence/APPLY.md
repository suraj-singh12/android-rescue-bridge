# Integration for Codex

| Item | Value |
|---|---|
| Repository | `suraj-singh12/android-rescue-bridge` |
| Baseline | `origin/dev` at `7209f44f5d311475224cb8ee5754e470293ce02b` ("Merge pull request #76 from suraj-singh12/codex/75-readme") |
| Patch | `0001-Remote-add-isolated-R0.2-connectivity-qualification-.patch` (one commit, 50 files, +9,479 lines) |
| Scope | New directory `android-rescue-remote/connectivity-r02/` only. No changes to `android-rescue-local/`, the existing Remote prototype, CI or root docs. |
| Author identity in the patch | `R0.2 qualification agent <r02-agent@noreply.invalid>`. Amend to the integrating identity. |

## Apply (on a new issue branch from current dev, per AGENTS.md)

```bash
git fetch origin
git switch -c <issue-branch> origin/dev        # verify origin/dev is still 7209f44, or rebase
git am /path/to/0001-Remote-add-isolated-R0.2-connectivity-qualification-.patch
git commit --amend --reset-author --no-edit    # optional
```

## Verify

```bash
cd android-rescue-remote/connectivity-r02
(cd relay-worker && npm ci)
go vet ./... && go test ./... && go test -race ./...
cd ../../android-rescue-local && python3 -B -m unittest discover -s tests
cd .. && python3 -B -m py_compile android-rescue-remote/relay/*.py android-rescue-remote/mac/*.py && bash -n android-rescue-remote/mac/remote_rescue.command
```

R0.2 ran these on a fresh dev checkout with the patch applied (`../evidence/integration-verify.log`).

## Notes

- This is a prototype at a qualification gate. Do not wire it into Local or into any shipped app, and do not deploy the worker before gates G2 and G3 are closed by the owner.
- The module path is `github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02` (Go 1.25). The worker pins wrangler 4.177.0 in `package-lock.json`.
- Existing CI does not build this module. Adding a job is optional (see HANDOFF next steps).
