# Security and privacy model

- The workspace binds only to `127.0.0.1` and uses a random per-launch browser token. Requests carrying an Origin must match the loopback Host. A nonce-based content security policy confines scripts and API calls to the local page.
- Phone Shell accepts ordinary device-terminal bytes. The locally bundled emulator blocks clipboard, hyperlink, palette, title and host-window effects from device output. [Terminal dependencies and controls](TERMINAL_DEPENDENCIES.md)
- It is not a remote access service, relay, internet-facing ADB exposure or persistent backdoor.
- Operations use ordinary authorized ADB capabilities. No lock bypass, root exploit, sandbox bypass, credential extraction, hidden collection or unconsented sensitive-data acquisition is implemented.
- Android debugging authorization and a verified phone generation remain prerequisites. Ordinary reviewed copies require an explicit Start copy action or affirmative inline Mac ADB response for the exact reviewed file scope and destination. Partial coverage needs a separate acknowledgement.
- [Outbound writes](OUTBOUND.md) require explicit review. Share lists picked Mac items by name, size and count through a token-protected loopback route that opens no file contents, and checks the reviewed destination names on the phone. The worker repeats the no-overwrite check before each write. Keep the local journal private because it records paths, digests and package selections. Terminal arguments never run through a host command shell. Keep the native picker script static.
- Advanced collection requires a reviewed scope and explicit start. Android controls device access. The CLI accepts the legacy --authorized flag without prompting for ownership.
- Category discovery retains a temporary catalog scoped to the verified generation. Selection and review refer to catalog entries by ID and revision. The review rechecks canonical paths within readable roots before the worker can copy approved files.
- A Mac ADB inline approval token binds one verified tab to an exact file and destination. Only an affirmative response to that token can admit its copy. Tab closure, expiry, interrupt and generation retirement retire pending approval. The existing destination-inode and no-overwrite checks guard publication.
- Case data can contain personal data and must remain outside source control.
- Diagnostic export redacts device identifiers and network endpoints; pairing secrets are not stored or exported.
- scrcpy is interactive control and can change the device. Do not describe a session using it as write-blocked.
- Local SHA-256 verifies acquired output integrity/resume state; it does not prove a live source file was immutable during copying.


## Report a security concern

Use [GitHub’s private vulnerability reporting](https://github.com/suraj-singh12/android-rescue-bridge/security/advisories/new) if the repository has enabled it. If unavailable, ask the maintainer for a private reporting channel without posting vulnerability details. Include the version and a minimal reproduction with synthetic data. Keep tokens, device identifiers, case files and personal paths out of public issues.
