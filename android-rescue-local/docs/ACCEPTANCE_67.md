# Local outbound acceptance

[Issue #67](https://github.com/suraj-singh12/android-rescue-bridge/issues/67) · [Operator guide](OUTBOUND.md) · [Test commands](TESTING.md)

The implementation PR records the exact candidate and CI run. Branch point 87e8afa6f48bf962fc6b5cf41d6ee030436f17ac reconciles the owner-authorized [Phase A corrections](ACCEPTANCE_63.md) with stable 08ef2ad2f10061a84b78c71e5142194e1566ec9c. Both carry the tree of [#64](https://github.com/suraj-singh12/android-rescue-bridge/pull/64) candidate ddbb93a37a718de4f15529e567fe453bed5ba008. Phase B targets dev only.

## Controlled evidence

The Chromium regression uses real loopback routes, isolated workers and a host-backed ADB simulator. The APK simulator reads independent fixture metadata from ZIP comments to update its own package table. It does not run Android code. A separate SDK 36 aapt2 link probe produced an unsigned code-free APK. The manifest reader identified com.example.review version 38.

| Feature | Controlled check |
| --- | --- |
| Send | Compact GUI review, Back and restored selection, phone folder browser, nested Unicode name, second source and empty folder. Read back the actual files under simulated Download. |
| Verification | The 13-byte nested file has SHA-256 `06ef5892a96037b4eaac8d9b3dd5ee8765933a1f199b36cea53d2a163e091ae0`. Compare all 12,582,912 bytes of a larger transfer. A missing SHA command produces size-only evidence. |
| Refusal and retry | Reject changed files, stale or reused tokens, destination injection, protected paths, denial and wrong-phone retry. Corrupt staging leaves no final file. An unrelated collision survives a partial batch and the retry excludes the completed file. |
| Install | Install two independent fixtures together. Mac ADB installs another standalone and one base with config.en. Assert version 17 and both split identifiers. Reject malformed archives, incompatible sets, existing apps and mismatched post-install versions. |
| Android errors | Propagate simulated policy, signing, version, storage, missing split and ABI errors. Native Android still decides compatibility. |
| Terminal and Activity | Quoted push, install and install-multiple, inline confirmation, structured results, Ctrl-C during a staged upload, transport loss, old-generation refusal and a reviewed same-phone retry. Existing regressions cover independent Phone Shell tabs, inbound transfers, case verification, resume and Tools. |

[Transfer review](images/issue67-send.png) · [Completed send](images/issue67-results.png) · [Installation review](images/issue67-install.png) · [Mac ADB](images/issue67-terminal.png)

## Outstanding physical checks

- [ ] On macOS use the native picker over USB and Wi-Fi. Send multiple files and a large nested folder. Verify exact bytes, hashes, conflicts and a denied destination on the phone.
- [ ] Repeat a quoted push in Mac ADB. Cancel during a write, unplug and reconnect. Check staging, no incomplete final file, separate shell continuity and deliberate file-level retry.
- [ ] Install trusted signed standalone APKs and a complete exported split set from both interfaces. Check Android prompts, version, paths and split names. Confirm an existing app and its data remain intact.
- [ ] Exercise a restricted install and disconnect during installation. Check actual Settings and package state before any retry.
- [ ] Review compact and desktop layouts with Terminal open, keyboard focus, Activity history and the original [Tools checklist](ACCEPTANCE_63.md). Check Finder, Safari, optional scrcpy and OEM permissions separately.
