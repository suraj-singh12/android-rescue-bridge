# Remote experimental programme — preservation record

Preservation only; not a product integration or release. Branch base: dev `b7123210cb2ba2e280fece0623bb8d1d53478b34`; original R0–R0.3 engineering baseline `7209f44f5d311475224cb8ee5754e470293ce02b`.

- R0: [feasibility](README.md); source archive identifies commit `3f1788a11909e3a57ee192383a823e27d6969bea`.
- R0.1: [addendum](r0.1/README.md); supplied commit `c78e56b`. Historical R0 revisions are retained in the preceding branch commit.
- R0.2: [prototype](../../connectivity-r02/README.md), [delivery handoff and evidence](../../connectivity-r02/preserved-evidence/HANDOFF.md).
- R0.3: [prototype](../../companion-r03/README.md), [delivery handoff and evidence](../../companion-r03/preserved-evidence/HANDOFF.md), [transport selection](../../companion-r03/docs/TRANSPORT_SELECTION.md).
- R0.4: [security review](../../companion-r03/docs/SECURITY_REVIEW_R04.md), [qualification record](../../companion-r03/docs/QUALIFICATION_R04.md), [handoff](../../companion-r03/docs/HANDOFF_R04.md), [physical acceptance](../../companion-r03/docs/PHYSICAL_ACCEPTANCE.md). The fixes are applied in place in `companion-r03/` on top of `06f1faa737317ff715f1564625891bccaf4d734c`. The evidence archive is delivered separately and not committed.

R0.2 and R0.3 supplied patches were applied in an isolated Git staging tree; all 213 source files matched the exported source byte-for-byte. R0.3's copy of the R0.2 patch has only a commit-header and subject difference. Source scope is unchanged. Original evidence is bundled in each prototype's preserved-evidence/qualification-evidence.zip. Test APKs, desktop executables and private signing material are not in Git. The original archive checksums below identify the full private deliveries. R0 and R0.1 archive scope is the feasibility documentation only.

## Original archive SHA-256

- `Android-Rescue-R0.zip`: `cdafe429870f2c870669fd7e00d3a97c5d7de440d558ed3f5a79dd2710671e3b`
- `android-rescue-remote-R0.1-feasibility.zip`: `db28e0fd65da710d435cdd304ff4bf732118dee6b0e1fee7a4566b353b050545`
- `android-rescue-remote-R0.2.zip`: `d9c9114a738a41e87b9a558a62e6f1203c8d648cb779a66b1ff19394137ce961`
- `android-rescue-remote-R0.3.zip`: `e8eecef182717bbe3cd0914a4e4dfd47527a127c88639a14176f600c8ef6760c`

## Next safe action

R0.4 is complete at the physical acceptance gate (G1). Physical validation is **pending**. Next, the owner runs `companion-r03/acceptance/accept-mac.sh` with one Android 12+ phone and an Apple-silicon Mac on the same Wi-Fi, about 45 minutes ([procedure](../../companion-r03/docs/PHYSICAL_ACCEPTANCE.md)).

- No deployment, no Remote integration into Local, no promotion.
- The Cloudflare relay remains disabled: permitted use is still unconfirmed (official terms pages returned HTTP 403 on 24 December 2026).
- ₹0 budget; no billing.
- No physical Android, carrier or macOS runtime qualification is claimed. R0.4 evidence is from host tests, host builds and simulation.
- Test signing credentials referenced in source are deliberately public test values only. Do not distribute the test APKs.
