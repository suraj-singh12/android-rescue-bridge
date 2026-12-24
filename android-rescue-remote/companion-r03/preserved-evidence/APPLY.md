# Integration for Codex

| Item | Value |
|---|---|
| Repository | `suraj-singh12/android-rescue-bridge` |
| Baseline | `origin/dev` at `7209f44f5d311475224cb8ee5754e470293ce02b` |
| Patch 0001 | `0001-Remote-add-isolated-R0.2-connectivity-qualification-.patch`: R0.2 prototype, needed by R0.3's lineage and evidence |
| Patch 0002 | `0002-Remote-add-R0.3-Android-Companion-prototype-and-tran.patch`: `android-rescue-remote/companion-r03/`, 163 files, +26,835 lines |
| Scope | Only `android-rescue-remote/connectivity-r02/` and `android-rescue-remote/companion-r03/`. No changes to Local, the ADB-tunnel Remote, CI or root docs. |
| Authors in patches | Agent placeholder identities. Amend them to the integrating identity. |

## Apply (new issue branch from current dev, per AGENTS.md)

```bash
git fetch origin
git switch -c <issue-branch> origin/dev        # check origin/dev is still 7209f44, else rebase
git am 0001-*.patch 0002-*.patch
```

## Verify

```bash
C=android-rescue-remote/companion-r03
(cd $C/relay-worker && npm ci && npm test)
(cd $C/core && go vet ./... && go test ./... && go test -race ./...)
(cd $C/android && . scripts/env.sh && scripts/build-apk.sh ../core)     # needs Android SDK 36, NDK r27c, JDK 21
(cd android-rescue-local && python3 -B -m unittest discover -s tests)
```

R0.3 ran exactly this on a fresh dev checkout (`../evidence/integration-verify.log`).

## Notes

- The relay must stay disabled (`RELAY_ENABLED=0`) until the owner confirms the Cloudflare terms (gate G2). Do not run `wrangler deploy`.
- The TEST-ONLY keystore and the generated `arrcore.aar` are git-ignored. `build-apk.sh` regenerates both.
- Existing CI does not build these modules. Adding jobs is optional and needs the Android SDK, NDK and Node on the runner.
