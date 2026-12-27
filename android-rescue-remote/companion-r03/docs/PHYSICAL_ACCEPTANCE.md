# Try Rescue Companion R0.6

Use only synthetic files on a phone you control. This debug build is for evaluation. Keep the original phone and backups intact. This test never changes your firewall, reboots your phone or removes an app.

## Start on an Apple Silicon Mac

Use Android 12 or later, one unlocked test phone with USB debugging authorised for this Mac, private Wi-Fi without client isolation, Android Platform Tools (adb), Node 24 LTS or 22.19+ LTS and npm. Allow about 4 GB free on the Mac and 650 MB on the phone. The first run downloads pinned npm packages. No cloud account is needed. Verify the ZIP against the separately delivered SHA-256, extract once in Downloads and run in Terminal.

```bash
cd ~/Downloads/Rescue-R06 && bash accept-mac.sh --resume
```

If macOS blocks the verified test binary, review Privacy & Security. Do not disable Gatekeeper or the firewall. Use a network where Node can already accept private connections. An occupied port or a blocked listener needs resolving before a retry. If multiple adapters are active, select Wi-Fi with ARR_LAN_IP set to the Mac's private address. A signature mismatch needs manual review. Never uninstall an app containing data to make this test pass.

1. Leave the cable connected for setup. The script checks the installed APK hash and the 22 fixture hashes including a 512 MiB file. A matching R0.5 set can be reused. If ARR-Test exists with different contents, move it aside yourself before retrying. Do not select personal folders.
2. On the phone use the sliders, enter the private test address printed by the Mac and choose Done. Add folder → ARR-Test → allow read access. Choose 15 min. Allow notifications. Each prompted session needs Start sharing, a fresh invite sent privately and copied on the Mac, then Return. Compare **every digit** with the Mac. Deny a mismatch. Tick the box and tap Allow only on a match. Stop and Review folders between sessions.
3. A7 forces the local relay. Deliberately spend 15–30 seconds comparing. Wait for NOW before tapping Stop in the notification. The small file must verify and the interrupted file must stay unpublished.
4. A6 and A5 normally share one session. Lock the phone after approval. Leave it locked through five minutes and the first small and large copies. At NOW turn Wi-Fi off for ten seconds then back on. Answer the observations honestly. A5 needs a verified positive resume offset. If A5 runs alone, stay awake for its NOW prompt.
5. Stop sharing. Review results.md. Return **only** the reviewed R06-physical-run-….zip inside the run directory in ~/arr-r06-acceptance. It contains the checklist and filtered diagnostics. Keep raw receipts, addresses, clipboard, keys, invites and logs private. Clear the clipboard. Retain fixtures for retries. Afterwards remove only your synthetic folders and revoke USB debugging if enabled for this test.

Run again with --resume to skip passed A7/A6/A5 checks for the same build, phone and fixture set. Use --check A7, --check A6, --check A5 or --check A3 to force one. --full adds the A1–A3 direct session and A9 second-key check. A11 is the client launch. A4 true internet, A8 expiry and A10 reboot remain separate observations. Do not reboot solely to repeat R0.5. A failed connection blocks dependent checks. It cannot certify or disprove their behaviour.

## Try the separate Mac preview

Finish the script first so the port is free. Double-click Rescue.command in the extracted folder or run bash Rescue.command there. No USB is used for recovery. Keep the Mac awake. The preview copies **all** authorised files. A private receipt and recovered files live under ~/Android Rescue R06. Check the receipt on the Mac even if the phone says the session ended. Existing files are kept, so retries may make additional copies.

**Help by private message** works without the local listener. Choose a tiny test folder. The Mac copies a request. Send it using a trusted private channel. On the phone add the folder, choose Use private messages instead if a test address is set, copy the request and tap Paste request. Send reply privately. Copy the reply on the Mac and press Return within five minutes. Compare codes independently by voice or in person before checking and allowing. Keep both devices online. These messages contain network addresses and temporary secrets. Do not forward them. A blocked path or network switch can require a new request. For an independent test turn phone Wi-Fi off before starting, use permitted mobile data and record just network types, outcome, time and receipt verification. No internet relay is provided.

**Pair my Mac** needs Apple Command Line Tools (swiftc), a secure phone screen lock, private Wi-Fi and a stable Mac address. From the empty home screen choose My Devices → Add trusted computer → select only ARR-Test → Connection settings if needed → Start pairing. Confirm screen lock. Send the invitation to your own Mac and copy it. Press Return, verify the code, tick and Trust Mac. Check that both ends saved the pairing. Stop. On partial setup remove both records before retrying.

**Recover from my phone** starts the Mac listener. Pause at the copy question. Open Companion → My Devices → Make available for 30 min → confirm screen lock. Optionally restrict to unmetered networks first. Answer y on the Mac. No code or further phone prompt is expected during that window. Test Stop, expiry and removal. If the Mac address changes, re-pair. Keep the same Mac destination to retry interrupted files. A stopped service cannot wake itself.

**Remove access** with Stop, Review folders → My Devices if needed → Remove computer on the phone, then Forget this phone on the Mac. Confirm another recovery fails. Removal does not delete recovered files. Check TalkBack, large text, rotation, notification controls and screen-off behaviour. Record only synthetic observations. Keychain, Android Keystore, lock-screen and real network behaviour all need physical confirmation.
