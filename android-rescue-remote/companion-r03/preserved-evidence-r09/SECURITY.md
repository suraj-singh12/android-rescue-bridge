# R0.9 · security and privacy review

Scope: saved copies (restic on the Mac, optional off-Mac copy), optional Syncthing integration, the saved-copy notice to the phone, offer ranking of private-network addresses, and the R0.9 kit. R0.6–R0.8 reviews remain in force ([R0.8](../preserved-evidence-r08/SECURITY.md)). Host review and tests only; no physical, macOS or provider check.

## Boundaries kept

* **Assisted Rescue and My Devices stay separate.** Saved copies exist only for phones paired through My Devices and only from folders the phone owner authorised (authorised ∩ granted ∩ requested, D-52). Assisted sessions never create saved copies.
* **No new phone capability.** The phone's operation set (hello, list, get, ping) is unchanged; no write, delete, shell, ADB, accessibility or permission path was added. The Android manifest policies pass unchanged for debug and release ([debug](results/android-policy-debug.txt), [release](results/android-policy-release.txt)). The R0.9 APK adds one text line and parses one optional JSON field.
* **Every persistent feature is separately visible and revocable.**

| Feature | Turned on by | Visible where | Turned off by |
|---|---|---|---|
| Ongoing recovery (R0.7) | Phone owner, consent | Phone notification, My Devices | Phone: turn off, remove computer, stop code |
| Scheduled copies (R0.7) | Phone owner, "Allow scheduled copies" | Phone My Devices | Phone switch |
| Saved copies (R0.9) | Mac owner, "Turn on saved copies" (recovery code shown once) | Mac page; phone R0.9 shows "Last copy checked on your Mac" and whether versions and an off-Mac copy exist | Delete the folder and Keychain items; the phone switch stops new copies |
| Off-Mac copy (R0.9) | Mac owner types a location | Mac page ("also copied to …", credentials hidden), phone line | "Stop copying there" |
| Continuous copies (R0.9) | Phone owner installs Syncthing-Fork and shares a folder; Mac owner links the ID and accepts each folder | Syncthing-Fork on the phone; Mac card | "Stop continuous copies" (also on Forget), or remove the Mac in Syncthing-Fork |

* **Nothing is enrolled, uploaded or widened silently.** Saved copies require an explicit click; no data leaves the Mac unless the owner types an off-Mac location; Syncthing folders are accepted only one by one and only when the linked phone offers them (`autoAcceptFolders` false; the accept handler checks the pending list); Syncthing does not start unless a phone is linked or the owner starts it.
* **Old copies are never presented as current.** Restores land in `Recovered from saved copies/<date time>`; every restore job and the file browser say "the phone as it was on …, not what is on the phone now"; files absent from the newest copy are labelled.

## Cryptography and secrets

* No custom cryptography. restic encrypts with AES-256 in counter mode and Poly1305-AES authentication and derives key-encryption keys with scrypt (restic design, [encryption doc](https://github.com/restic/restic/blob/75f92f22d9e8966216797e1601d65b55b73c9c18/doc/070_encryption.rst)). Syncthing uses TLS 1.3 between devices and its own folder encryption for untrusted devices.
* The Mac's repository password is 256 random bits, created by the app, stored as a non-synchronising Keychain item readable only when the Mac is unlocked (`vault9.swift`, `kSecAttrAccessibleWhenUnlockedThisDeviceOnly`). It reaches restic through an inherited pipe (`--password-file /dev/fd/3`), never through arguments or the environment; restic's environment is rebuilt from an allow-list so inherited `RESTIC_*` variables cannot redirect the repository or password.
* The **recovery code** is 150 random bits in six groups, added as a second restic key. It is shown once (page or terminal), never stored, logged or written into JSON results; the desktop capture check confirms it does not remain in the page after dismissal, and the kit's results contain none (rehearsal check). Making a new code replaces it on every repository.
* restic writes the computer's host and user names into its plain-text key files. R0.9 replaces the initial key with keys labelled "arr" (`TestVaultLifecycle` checks the key file). On an append-only server the initial key cannot be removed, which the app logs; the names then remain visible to that server's operator (the owner).
* Each snapshot embeds a manifest with the SHA-256 the phone reported for every file. Restores are published only when content matches; mismatches are deleted from staging and reported as damaged (`TestR09CorruptedSavedCopy`).

## Threat review

| Threat | Effect | Mitigation | Residual risk |
|---|---|---|---|
| **Lost or stolen phone** | Saved copies on the Mac and off-Mac are unaffected; the phone holds no saved-copy key | Use the Mac or the stop code to end ongoing recovery (R0.7); recover from saved copies | Data on the phone itself is outside scope |
| **Compromised or stolen unlocked Mac** | Attacker can read the local plain copies (as in R0.7) and, while unlocked, the Keychain password; can delete local saved copies | FileVault (owner); an **append-only** off-Mac server keeps history the Mac cannot delete (`TestR09AppendOnlyServerAndQuota`); owner can replace the recovery code | Off-Mac folders and rclone storage without append-only can be deleted with the Mac's credentials |
| **Stolen backup credentials** (rclone config, NAS password) | Access to encrypted data only | restic encryption; the password is not in rclone's config; file names hidden (checked on WebDAV) | Metadata: sizes, counts, timing |
| **Malicious or compromised storage provider** | Can delete, withhold or corrupt data, cannot read it | restic authenticated encryption; `check` and per-file SHA-256 detect tampering; a second location restores (`TestR09CorruptedSavedCopy`) | Rollback to an older but valid repository state is not detected across sessions |
| **Revocation during offline operation** | Phone removes the Mac while the Mac is offline | New copies need the phone; existing saved copies remain (they are the owner's own data on the owner's Mac) | Removing a computer does not delete what it already saved; documented |
| **Expired authorisation** (90-day consent) | Phone stops serving | No new copies; saved copies stay restorable | — |
| **Changed folder permissions** | Android revokes a grant or the owner removes a folder | Phone serves only still-granted folders (D-52); the next saved copy lists the folder's files as gone; earlier copies keep them; a mass disappearance is flagged unusual and the previous copy is protected | Owner must notice the "unusual change" message |
| **Ransomware or malicious edits on the phone** | New versions are encrypted junk | Changed files become new versions; >50 % of ≥20 files changed or deleted marks the copy unusual, tags the previous copy `keep-before-change` and pauses clean-up 30 days | A slow, gradual attack under the threshold ages out by the retention rule (owner's choice; "Always" keeps everything) |
| **Key loss** (Mac lost, Keychain gone) | Mac key unavailable | Recovery code opens every repository with stock restic (`TestR09RcloneWebDAVNewMac`, kit "new computer" check) | Losing both the Mac and the written code makes saved copies unrecoverable, by design |
| **Backup deletion and retention** | Old versions removed | Only the owner's retention rule removes copies, at most daily, never during a hold, never the newest copy, never `keep-before-change`; append-only destinations refuse it | Retention on an off-Mac copy follows the rule after the hold |
| **Storage exhaustion** | Copies stop | Refused cleanly with a clear message; existing copies intact (HTTP 507 test; owner storage limit covers local copies plus saved copies) | Owner must free space |
| **Logs, metadata and diagnostics** | Leak of names or locations | Kit results and diagnostics contain no file names, paths, codes, keys or addresses; the page shows off-Mac locations without credentials (`TestDescribeHidesCredentials`); restic errors are reduced to path-free text (`TestClassify`) | The private journals and saved-copy status on the Mac contain file names (owner-only files, as in R0.7) |
| **Syncthing exposure** | A second daemon with network listeners | Started only when linked; GUI/REST on 127.0.0.1 with a random API key per launch; usage and crash reporting and automatic upgrade disabled before first start; remote folders never auto-accepted; receive-only so the Mac cannot send changes back | Syncthing's global discovery and public relays learn device IDs and IP addresses (documented by Syncthing); the owner may turn relaying off in Syncthing-Fork |
| **Syncthing-Fork on the phone** | A separate app with broad storage access | Installed and controlled by the owner; Android Rescue does not configure it | Its permissions are the owner's choice; outside Android Rescue's control |
| **Untrusted encrypted helper** (beta) | Stores ciphertext and names in encrypted form | Folder password never leaves trusted devices; test confirms no readable names or plaintext on the helper | Syncthing marks the feature beta |
| **Private-network addresses in offers** | Offers reveal a `fd7a:115c:a1e0::/48` address | The offer is sealed (D-48), read only by the paired peer | — |
| **Downloaded engines** | Supply chain | Pinned versions and SHA-256 from each project's published sums; files under `~/Android Rescue R07/tools` only; no sudo | Trust in GitHub release integrity |

## Negative tests added

`TestClassify` (paths cannot change error classes or leak), `TestVaultLifecycle` (wrong key, removed recovery code, host name absent), `TestDescribeHidesCredentials`, `TestSafeNames`, `TestR09SavedCopyNoticeOldPhone` (future-dated notices ignored), `TestR09AppendOnlyServerAndQuota` (deletion refused, 507), `TestR09CorruptedSavedCopy` (damage never published), desktop capture (403 without token and from a foreign origin on the new endpoints; no recovery code left in the page), kit rehearsal (no code in results).

## Defects found during review and qualification (fixed)

* restic error classification matched words inside paths (a test folder named "…Quota…" became "no space"); classification now ignores path tokens.
* Removing restic's initial key could pick the current key and fail; the removal now opens the repository with the new key (`--key-hint`).
* Syncthing could contact public discovery and relay services before the first options were applied; settings are now written before the first start.
* A port probed for Syncthing could be taken before it bound; start is retried (found by the race run).
* `restic tag` rewrites snapshot ids; protection of the pre-change copy is checked by tag, not id.
* A file the phone refused (link leaving the folder) marked saved copies "partial"; refused files are now counted separately.

## Gates

G2–G4 (public relay deployment) stay closed. Public distribution would additionally need: a release-signed APK, restic's dependency licence texts collected, a notarised Mac build, and a physical review of the Keychain prompts.
