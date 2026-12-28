# R0.11 desktop captures

Headless Chromium against `arr-r07-sim` on this Linux host: the real Go phone agent with synthetic folders and a simulated owner who approves ([script](../../../acceptance/r011/desktop-gallery.mjs), [log](../../results/desktop-capture.txt)). The last two use `--shared`: approved windows show the simulated phone's whole shared storage, with a synthetic `Android/data`. No macOS, phone or network result. 1100 px wide unless noted; paths show the temporary capture folder.

| File | State |
|---|---|
| e01-folders-selected.png | Two folders selected: "Download 2 items with folders" |
| e02-download-folders-choice.png | Folders keep structure and empty folders; keep both or skip files already on this Mac |
| e03-folder-download-paused.png | A folder download paused, with overall progress, Resume and Cancel |
| e04-folder-download-done-verified.png | Done: 12 of 12 files, 2 folders, every file verified |
| e05-copy-folder-conflict-choices.png | Copying a folder where names are taken: keep both, skip or replace files; keep both folders or merge |
| e06-folder-copied.png | Burst (1) and Camera (1) next to the originals |
| e07-move-into-itself-refused.png | Moving Camera into Camera: Incomplete, "a folder cannot go inside itself", Retry |
| e08-trash-put-back.png | The Trash, an item selected, **Put back** |
| e09-put-back-done.png | Back where it was |
| e10-folder-uploaded-with-empty-folder.png | An uploaded folder with its empty subfolder |
| e11-narrow-dark-groups.png | 390 px, dark |
| e12-all-shared-storage.png | "All shared storage · Changes allowed until …": the volume *Internal storage* with free space |
| e13-android-private-folders-hidden.png | Inside `Android`: only `media`; `data` and `obb` are not shown, and listing `Android/data` is refused |
