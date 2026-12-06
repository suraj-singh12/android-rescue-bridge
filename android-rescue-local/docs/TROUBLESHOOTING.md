# Troubleshooting

- **No device**: enable developer options and USB debugging, reconnect the cable, then Scan devices.
- **Unauthorized**: unlock the phone and accept the debugging prompt for this Mac.
- **Wireless pairing fails**: use the pairing endpoint and code shown by Android at that moment; pairing endpoints differ from connection endpoints.
- **Offline transport**: reconnect USB/wireless and rescan. Retry only after the selected serial is verified again.
- **Permission denied/inaccessible data**: ordinary authorized ADB cannot bypass Android permissions. The item remains a reported failure.
- **Partial/interrupted case**: open Rescue History and resume the case. Verified completed files are not recopied.
- **Stale hash manifest**: new case work completed after the last hash. Run Hash manifest to re-verify current local output.
- **adb or scrcpy missing**: install Android platform-tools or scrcpy; scrcpy is optional.
- **Workspace does not open**: run `./android-rescue.command` from Terminal and copy the loopback URL printed there.

For persistent failures, export redacted diagnostics before sharing.
