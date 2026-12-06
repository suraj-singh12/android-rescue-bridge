# Operator guide

1. Open the workspace and connect an authorized device from **Connection**.
2. Confirm the authorization acknowledgement in **Rescue** before sensitive operations.
3. Choose a case or create a new one. Cases are the unit of evidence, resume state and reports.
4. Use full rescue only when broad acquisition is appropriate. Prefer targeted fetch, categories, metadata or diagnostics when scope should be narrower.
5. Use **Storage** for lazy browsing and **Scan & Search** for recursive discovery. Scans can be partial or cancelled; the UI states that explicitly.
6. Use **Operations** to monitor independent jobs. Pause/cancel/resume where supported and retry failed or interrupted process operations after correcting the cause.
7. Use **Terminal** for persistent independent adb shell sessions. Terminal input is operator-initiated and is not replayed automatically after reconnect.
8. Use **Rescue History** to open outputs, inspect pending/failure/verification state, or resume eligible work against the same verified device.
9. Use **Diagnostics** for connection and operation troubleshooting; export the redacted copy when sharing.

Android is live during acquisition. The product reports copied, skipped, failed and pending work rather than promising a complete forensic image.
