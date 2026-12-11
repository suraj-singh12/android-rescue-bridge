# Security and privacy model

- The workspace binds only to `127.0.0.1` and uses a random per-launch browser token. Requests carrying an Origin must match the loopback Host. A nonce-based content security policy confines scripts and API calls to the local page.
- Phone Shell accepts ordinary device-terminal bytes. The locally bundled emulator blocks clipboard, hyperlink, palette, title and host-window effects from device output. [Terminal dependencies and controls](TERMINAL_DEPENDENCIES.md)
- It is not a remote access service, relay, internet-facing ADB exposure or persistent backdoor.
- Operations use ordinary authorized ADB capabilities. No lock bypass, root exploit, sandbox bypass, credential extraction, hidden collection or unconsented sensitive-data acquisition is implemented.
- Sensitive exports require explicit operator acknowledgement in the Rescue surface.
- Case data can contain personal data and must remain outside source control.
- Diagnostic export redacts device identifiers and network endpoints; pairing secrets are not stored or exported.
- scrcpy is interactive control and can change the device. Do not describe a session using it as write-blocked.
- Local SHA-256 verifies acquired output integrity/resume state; it does not prove a live source file was immutable during copying.
