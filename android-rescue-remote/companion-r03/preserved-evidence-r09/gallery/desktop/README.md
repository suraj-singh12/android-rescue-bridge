# R0.9 desktop captures

Headless Chromium against `arr-r07-sim` with the real restic 0.20.0 and Syncthing v2.2.0 on this Linux host ([script](../../../acceptance/r09/desktop-gallery.mjs), [log](../../results/desktop-capture.txt)). Simulated phones and synthetic files only; no macOS, phone or network result. 1100 px wide unless noted. Folder paths show the temporary capture folder.

| File | State |
|---|---|
| r01-saved-copies-off.png | Saved copies off; device cards explain how to get one |
| r02-recovery-code-once.png | Recovery code shown once after turning saved copies on (a throwaway code for a deleted test repository) |
| r03-saved-copy-verified.png | After one automatic copy: date, files, size, "test recovery passed"; one file the phone refused is reported |
| r04-phone-unreachable-offer-saved.png | The phone is gone; a live request waits and offers the saved copy instead. The card still reads "Online": by design the phone reports presence at most hourly (D-49), so the request, not the badge, shows unavailability |
| r05-saved-versions.png | Saved copies of the phone, with the warning that they are not current contents |
| r06-saved-files-not-current.png | Files of one saved copy, all selected |
| r07-restore-complete-phone-dead.png | Restore complete with the phone gone, labelled with the saved copy's date |
| r08-deleted-files-in-earlier-copy.png | After three files were deleted on the phone: the earlier copy lists them as not on the phone now |
| r09-offmac-new-code.png | Off-Mac folder added (stands in for a USB drive); the recovery code is replaced |
| r10-saved-settings.png | Saved-copies settings with the off-Mac copy |
| r11-syncthing-offer.png | Continuous copies: the Mac's Syncthing ID and QR; a real Syncthing playing the phone offers "Camera" |
| r12-syncthing-up-to-date.png | The folder is accepted and up to date (25 files) |
| r13-my-devices-saved-dark.png | Dark appearance |
| r14-narrow-dark.png | 390 px wide, dark |

The automatic-copy switch reads off in these captures because the capture script starts copies through the page's own API instead of waiting for the schedule.
