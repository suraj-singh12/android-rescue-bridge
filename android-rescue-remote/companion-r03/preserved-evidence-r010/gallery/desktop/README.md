# R0.10 desktop captures

Headless Chromium against `arr-r07-sim` on this Linux host: the real Go phone agent with synthetic folders and a simulated owner who allows (after 6 s) or declines ([script](../../../acceptance/r010/desktop-gallery.mjs), [log](../../results/desktop-capture.txt)). No macOS, phone or network result. 1100 px wide unless noted. Paths show the temporary capture folder; the preview picture is generated.

| File | State |
|---|---|
| d01-my-devices.png | My Devices with Quick Rescue, Open files and Manage files… on each phone |
| d02-live-waiting.png | Open files asked the phone; waiting for its check-in |
| d03-live-folders-read-only.png | Connected: shared folders with free space and "read only"; permission pill "Read only" |
| d04-live-folder-selection.png | DCIM/Camera with two files selected; "Download 2 files" |
| d05-live-preview.png | Preview of a picture (not saved until downloaded) |
| d06-live-downloads-receipts.png | Transfers done, verified with SHA-256, saved paths, receipt file |
| d07-live-search.png | Search in subfolders ("burst"): matches with folder paths |
| d08-manage-waiting-for-owner.png | Ask to manage files: "Waiting for approval"; nothing changes unless the owner allows |
| d09-manage-allowed.png | "Changes allowed until <time>"; DCIM "can change", Documents "read only"; change buttons appear |
| d10-upload-name-taken.png | Upload with a name already in the folder: keep both (default) or replace to the phone's trash |
| d11-uploads-verified.png | Uploads verified on the phone; the clashing one saved as "IMG_0001 (1).jpg"; listing refreshed |
| d12-new-folder.png | New folder dialog |
| d13-move-paste-here.png | Move: one file picked, now in the destination folder with "Move 1 here" |
| d14-trash-confirm.png | Move to trash confirmation: dated, restorable, nothing erased |
| d15-after-trash.png | The folder after the change, with `.Android Rescue trash` |
| d16-read-only-folder-in-manage-session.png | Documents in the same session: change buttons disabled (not opened for changes) |
| d17-manage-dark.png | Dark appearance |
| d18-narrow-dark.png | 390 px wide, dark |
| d19-owner-declined.png | A second request declined on the phone: "the phone's owner declined the request" |
