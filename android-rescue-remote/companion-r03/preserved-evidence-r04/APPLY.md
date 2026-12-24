# Apply the R0.4 patch

The patch is one commit on top of branch `experimental/rescue-remote` at `06f1faa737317ff715f1564625891bccaf4d734c`.

```bash
cd android-rescue-bridge
git checkout experimental/rescue-remote          # must be at 06f1faa
git am path/to/0001-Android-Rescue-Remote-R0.4-security-review-fixes-and.patch
git rev-parse HEAD^{tree}                          # expect cfafc9f3d81cc121f52a01134fd6f38590935e6f
```

- Patch SHA-256: `38a937c62c1bbda99632b5481d38c8f8f6c58d46dafdf7ed71c2e4ce12425a83`.
- Verified on a fresh worktree of the baseline: `git am` applies cleanly and gives the same tree as the original local commit `421c863dad1e8ebc72d455454041ee0a77f89290`. The commit hash differs because the committer and date differ.
- Scope: 57 files. All are under `android-rescue-remote/companion-r03/`, except `android-rescue-remote/docs/feasibility/PRESERVATION.md` and `docs/programme/PROGRAMME_TRACKER.md`. `android-rescue-local/` is not touched.
- Not pushed, merged or published.
