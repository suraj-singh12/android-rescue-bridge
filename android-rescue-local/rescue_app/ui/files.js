const perPhoneDraft = new Map();
const categories = [
  ["photos", "Photos", "Photos and shared images", "image"],
  ["videos", "Videos", "Camera clips and shared videos", "file"],
  ["audio", "Audio", "Music and recordings", "music"],
  ["documents", "Documents", "PDFs, notes and office files", "file"],
  ["downloads", "Downloads", "All file types inside Download and Downloads folders", "download"],
  ["app-media", "App media", "All file types inside Android/media and supported app folders", "folder"],
  ["backups", "Backups and archives", "Archive and backup files in shared storage", "layers"],
];
let folderRequest = 0;
const fileCollator = new Intl.Collator(undefined, { numeric: true });
const fileDates = new Intl.DateTimeFormat("en", { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" });
const withinSelected = (d, path) => [...d.selected.keys()].some(item => path !== item && within(path, item));

function draft() {
  if (!perPhoneDraft.has(selectedIdentity)) perPhoneDraft.set(selectedIdentity, {
    root: "", roots: [], path: "", back: [], ahead: [], rows: [], selected: new Map(), categories: new Set(),
    filter: "", sort: "name", ascending: true, anchor: null, loadedGeneration: null, search: null, offset: 0,
  });
  return perPhoneDraft.get(selectedIdentity);
}

function dateLabel(text) {
  const date = new Date(text?.slice(0, 10) + "T12:00:00Z");
  return Number.isNaN(date.valueOf()) ? "—" : fileDates.format(date);
}

function sortedRows(d) {
  const query = d.filter.toLocaleLowerCase();
  const items = d.search ? d.search.rows : d.rows;
  return items.filter(entry => d.search || entry.name.toLocaleLowerCase().includes(query)).sort((a, b) => {
    const folders = Number(b.kind === "D") - Number(a.kind === "D");
    if (folders) return folders;
    const name = fileCollator.compare(a.name, b.name);
    const comparison = d.sort === "size" ? (a.size ?? -1) - (b.size ?? -1) :
      d.sort === "date" ? (a.modified || "").localeCompare(b.modified || "") : name;
    return (d.ascending ? 1 : -1) * (comparison || name);
  });
}
function shownRows() {
  const d = draft(), rows = sortedRows(d);
  return d.search ? rows : rows.slice(d.offset, d.offset + 100);
}
const selectable = entry => ["F", "D"].includes(entry.kind) && !entry.error;
function filesView() {
  const d = draft();
  if (!ready()) return `<div class="page">${intro("Browse files", "Connect and verify your phone to browse its shared storage.", "folder")}
    ${d.selected.size ? notice("Draft selection kept", "Your selection is here when the phone returns.") : ""}
    ${button("Go to Rescue", "connect-view", { style: "primary", tail: "arrow" })}</div>`;
  return `<div class="page browse-page">
    <div class="browse-intro">${intro("Files", "Shared storage on your verified phone")}
      ${actions(button("Send to phone", "send", { glyph: "share" }), button("Go to path", "go-path", { glyph: "search" }),
        button("Copy to Mac", "copy-menu", { glyph: "download", tail: "down" }))}</div>
    ${step === "selected" ? selectedItems(d) : folderBrowser(d)}
  </div>`;
}

function folderBrowser(d) {
  const sorted = sortedRows(d);
  const rows = d.search ? sorted : sorted.slice(d.offset, d.offset + 100);
  const offset = d.search?.offset ?? d.offset;
  const listed = d.search?.listed ?? sorted.length;
  const visible = rows.filter(selectable);
  const picked = visible.filter(row => d.selected.has(row.path)).length;
  const crumbs = [d.root];
  if (d.root && d.path !== d.root) {
    for (const segment of d.path.slice(d.root.length + 1).split("/")) crumbs.push(crumbs.at(-1) + "/" + segment);
  }
  const sort = (label, value) => `<th scope="col"${d.sort === value ? ` aria-sort="${d.ascending ? "ascending" : "descending"}"` : ""}>
    ${button(label + (d.sort === value ? d.ascending ? " ↑" : " ↓" : ""), "sort", { value, style: "sort-button", key: "sort-" + value })}</th>`;
  return `<section class="panel browser-panel" aria-label="Phone storage browser">
      <div class="browser-toolbar"><div class="browser-location">
        ${iconButton("Back to previous folder", "folder-back", "back", { disabled: !d.back.length })}
        ${d.ahead.length ? iconButton("Forward to next folder", "folder-forward", "arrow") : ""}
        ${iconButton("Up one folder", "folder-up", "up", { disabled: !d.path || d.path === d.root })}
        <nav class="breadcrumbs" aria-label="Folder breadcrumb">${crumbs.map((path, i) =>
          i === crumbs.length - 1 ? `<span aria-current="location">${escape(i === 0 ? "Phone storage" : basename(path))}</span>` :
          button(i === 0 ? "Phone storage" : basename(path), "folder", { style: "crumb", value: path, key: "crumb-" + path }) + icon("chevron")
        ).join("")}</nav></div>
        <div class="browser-find"><label class="filter-box">${icon("search")}<span class="sr-only">Filter current folder</span>
          <input type="search" autocomplete="off" placeholder="Filter this folder…" id="folder-filter" data-key="folder-filter" value="${escape(d.filter)}"${d.search ? " disabled" : ""}></label>
          ${button("Search subfolders", "search", { style: "text", disabled: !d.path })}
          ${d.roots.length > 1 ? button("Storage roots", "roots", { style: "text" }) : ""}</div></div>
      ${d.error ? notice("Can’t open folder", d.error, "warning") : ""}
      ${d.partial && !d.search ? notice("Some items couldn’t be listed", "The phone returned a partial list. Review shows the exact files that can be copied.", "warning") : ""}
      ${d.search ? `<div class="search-status"><div><strong>${d.search.active ? "Searching…" : d.search.partial ? "Partial search results" : `${d.search.matches} ${d.search.matches === 1 ? "result" : "results"}`}</strong>
        <span>“${escape(d.search.query)}” in ${escape(basename(d.path))} and subfolders</span></div>${actions(
          d.search.active ? button("Cancel search", "cancel-search", { style: "text" }) : "",
          button("Export results", "export-search", { style: "text", disabled: !rows.length }),
          button("Close results", "close-search", { style: "text" }))}</div>` : ""}
      <table class="file-table"><thead><tr><th scope="col"><span class="sr-only">Select</span></th>${sort("Name", "name")}${sort("Size", "size")}${sort("Date modified", "date")}</tr></thead>
      <tbody>${rows.length ? rows.map(entry => fileRow(entry, d)).join("") : `<tr><td colspan="4" class="empty-inline">${d.loading || d.search?.active ? "Looking for files…" : d.filter || d.search ? "No matching files or folders." : "This folder is empty."}</td></tr>`}</tbody></table>
      ${listed > 100 ? `<div class="list-paging"><span>${offset + 1}–${offset + rows.length} of ${listed}</span>
        ${button("Previous page", "browse-page", { value: offset - 100, disabled: offset === 0, key: "browse-previous" })}
        ${button("Next page", "browse-page", { value: offset + 100, disabled: offset + rows.length >= listed, key: "browse-next" })}</div>` : ""}
      ${filesSelectionBar(d, selectAllControl("select-all", "Select all visible items", picked, visible.length))}
    </section>`;
}

function filesSelectionBar(d, toggle = "") {
  const known = [...d.selected.values()];
  const filesOnly = known.every(row => row.kind === "F");
  const pickedCount = filesOnly ? countText(d.selected.size) : `${d.selected.size} ${d.selected.size === 1 ? "item" : "items"}`;
  const knownSize = filesOnly && known.every(row => row.size != null) ?
    " · " + size(known.reduce((total, row) => total + row.size, 0)) : "";
  const secondary = d.selected.size ? button("Clear", "clear-selection", { style: "text" }) +
    (step === "selected" ? "" : button("View selected", "selection")) : "";
  return `<div class="selection-bar"><div aria-live="polite">
    <strong>${d.selected.size ? pickedCount + " selected" + knownSize : "No items selected"}</strong>
    ${!d.selected.size ? "<span>Click a row to select it, or use its checkbox.</span>" :
      filesOnly ? "" : "<span>Folders include their subfolders.</span>"}</div>
    ${selectionActions("review-files", !d.selected.size, secondary, toggle)}</div>`;
}

function fileRow(entry, d) {
  const selected = d.selected.has(entry.path);
  return `<tr data-file-path="${escape(entry.path)}" class="${selected ? "selected" : ""}">
    <td class="check-cell"><label class="check-target"><input type="checkbox" data-file-select
      aria-label="Select ${escape(entry.name)}" data-key="select-${escape(entry.path)}"${selected ? " checked" : ""}${selectable(entry) ? "" : " disabled"}></label></td>
    <td><div class="file-name">${entryIcon(entry.kind === "D" ? "folder" : "file", entry.kind === "D" ? "folder-icon" : "")}<div>
      ${entry.kind === "D" && selectable(entry) ? button(entry.name, "folder", { value: entry.path, key: "open-" + entry.path, style: "file-button" }) : `<span class="filename">${escape(entry.name)}</span>`}
      ${!selectable(entry) ? `<small class="row-note">${escape(entry.error || (entry.kind === "P" ? "Permission denied" : "Unavailable"))}</small>` :
        !selected && withinSelected(d, entry.path) ? '<small class="row-note">Included through parent folder</small>' : ""}
      ${d.search ? `<small class="row-note">${escape(parent(entry.path))}</small>` : ""}</div></div></td>
    <td class="sizes">${entry.kind === "D" ? "—" : size(entry.size)}</td><td class="dates">${dateLabel(entry.modified)}</td></tr>`;
}

function ensureFolder() {
  const d = draft();
  if (ready() && !d.loading && d.loadedGeneration !== generation()) loadFolder(d.path, "stay");
}

async function loadFolder(path, history = "push") {
  const d = draft(), bound = generation(), nonce = ++folderRequest;
  d.loading = true; d.error = "";
  render();
  try {
    const result = await api("/api/storage/folder?" + new URLSearchParams({ path, generation: bound }));
    if (bound !== generation() || nonce !== folderRequest || !ready()) return;
    if (history === "push" && d.path && result.path !== d.path) { d.back.push(d.path); d.ahead = []; }
    if (history === "back") { d.ahead.push(d.path); d.back.pop(); }
    if (history === "forward") { d.back.push(d.path); d.ahead.pop(); }
    if (history !== "stay" && d.path !== result.path) {
      if (d.search?.active) api("/api/scan/cancel", { id: d.search.id }).catch(() => {});
      d.filter = ""; d.search = null; d.anchor = null; d.offset = 0;
    }
    d.path = result.path; d.roots = result.roots; d.root = d.roots.filter(root => within(d.path, root)).sort((a, b) => b.length - a.length)[0];
    d.rows = result.entries; d.partial = result.partial;
  } catch (error) {
    if (bound === generation() && nonce === folderRequest) d.error = error.message;
  } finally {
    if (nonce === folderRequest || draft() !== d) {
      d.loading = false;
      d.loadedGeneration = bound;
      render();
    }
  }
}

function categoriesView() {
  return `<div class="page categories-page">
    <div class="rescue-scroll" role="region" aria-label="Quick Rescue categories" tabindex="0" data-rescue-scroll="categories">
    ${steps(1)}${intro("Choose what to rescue", "Find matching files by category, then choose what to copy.", "layers")}
    <div class="panel category-list">${categories.map(([id, title, detail, glyph]) => `<label class="category-row">
      <input type="checkbox" data-category="${id}" data-key="category-${id}"${draft().categories.has(id) ? " checked" : ""}>
      ${entryIcon(glyph)}<span><strong>${title}</strong><small>${detail}</small></span></label>`).join("")}</div></div>
    <div class="page-actions">${button("Back", "connect-view", { glyph: "back" })}${actions(
      button("Browse exact files", "navigate", { value: "browse", style: "text" }),
      button(catalogDraft ? "Return to discovery" : "Discover files", "discover-categories", { style: "primary", tail: "arrow", disabled: !draft().categories.size }))}</div></div>`;
}

function changeSelection(path, { toggle = false, range = false, replaceVisible = false } = {}) {
  const d = draft();
  const entries = shownRows().filter(selectable);
  const visible = entries.map(entry => entry.path);
  const index = visible.indexOf(path);
  const anchor = visible.indexOf(d.anchor);
  if (index < 0) return;
  if (replaceVisible || (range && !toggle && anchor >= 0)) {
    for (const item of visible) d.selected.delete(item);
  }
  if (range && anchor >= 0) {
    for (const entry of entries.slice(Math.min(index, anchor), Math.max(index, anchor) + 1)) d.selected.set(entry.path, entry);
  } else if (toggle && d.selected.has(path)) d.selected.delete(path);
  else d.selected.set(path, entries[index]);
  if (!range || anchor < 0) d.anchor = path;
  cancelReview();
  render();
}

function selectVisible(checked) {
  for (const entry of shownRows().filter(selectable)) {
    if (checked) draft().selected.set(entry.path, entry);
    else draft().selected.delete(entry.path);
  }
  cancelReview();
  render();
}

function selectedItems(d) {
  const { query, sort } = d.selectionView;
  const filter = query.toLocaleLowerCase();
  const items = [...d.selected.values()].filter(entry => entry.path.toLocaleLowerCase().includes(filter));
  items.sort((a, b) => (sort === "size" ? (b.size ?? -1) - (a.size ?? -1) : 0) ||
    fileCollator.compare(a.name, b.name) || fileCollator.compare(a.path, b.path));
  return `<section class="panel browser-panel catalog-browser" aria-label="Selected items">
    <div class="browser-toolbar"><div class="browser-location">
      ${button(d.search ? "Search results" : "Back to folder", "selection-back", { glyph: "back" })}
      <strong>Selected items</strong></div>
      ${listFilters("selected", query, sort)}
    </div>
    ${items.length ? `<ul class="catalog-rows">${items.map(selectedItemRow).join("")}</ul>` :
      '<p class="catalog-empty">No names match this filter.</p>'}
    ${filesSelectionBar(d)}
  </section>`;
}

function selectedItemRow(entry) {
  const path = JSON.stringify(entry.path);
  return `<li class="catalog-row">
    <input type="checkbox" checked data-remove-selected="${escape(path)}" data-key="remove-${escape(path)}"
      aria-label="Remove ${escape(entry.path)}">
    ${entryIcon(entry.kind === "D" ? "folder" : "file")}
    <div class="catalog-name"><strong>${escape(entry.name)}</strong><small>${escape(entry.path)}</small></div>
    <div class="catalog-meta">${entry.kind === "F" && entry.size != null ? size(entry.size) : ""}
      ${button("Copy path", "copy-file-path", { style: "text", value: path, key: "copy-path-" + path })}</div>
  </li>`;
}

function returnToFolder() {
  const d = draft();
  navigate("browse");
  $("content").scrollTop = d.selectionView.scroll;
  if (!focusKey("selection")) focusKey("select-all");
}

document.addEventListener("input", event => {
  if (event.target.id === "selected-filter") { draft().selectionView.query = event.target.value; renderContent(); }
  if (event.target.id === "folder-filter") { draft().filter = event.target.value; draft().offset = 0; renderContent(); }
});
document.addEventListener("change", event => {
  const target = event.target;
  if (target.id === "selected-sort") { draft().selectionView.sort = target.value; renderContent(); }
  if (target.hasAttribute("data-remove-selected")) {
    const boxes = [...$("content").querySelectorAll("[data-remove-selected]")];
    const index = boxes.indexOf(target);
    const next = boxes[index + 1] || boxes[index - 1];
    draft().selected.delete(JSON.parse(target.dataset.removeSelected));
    cancelReview();
    if (!draft().selected.size) return returnToFolder();
    render();
    if (!focusKey(next?.dataset.key)) focusKey("selected-filter");
  }
  if (target.id === "select-all") selectVisible(target.checked);
  if (target.dataset.category) {
    const change = target.checked ? "add" : "delete";
    draft().categories[change](target.dataset.category);
    retireCatalog();
    cancelReview(); render();
  }
});
document.addEventListener("click", event => {
  const row = event.target.closest("[data-file-path]");
  if (!row || event.target.closest("button") || !ready()) return;
  const checkbox = row.querySelector("input");
  if (checkbox.disabled) return;
  if (event.target.closest("label") && event.target !== checkbox) return;
  event.preventDefault();
  const toggle = event.metaKey || event.ctrlKey || event.target === checkbox && !event.shiftKey;
  changeSelection(row.dataset.filePath, { toggle, range: event.shiftKey, replaceVisible: !toggle && !event.shiftKey });
});
document.addEventListener("dblclick", event => {
  const row = event.target.closest("[data-file-path]");
  if (row && !event.target.closest("button,input,label") && row.querySelector('[data-act="folder"]')) loadFolder(row.dataset.filePath);
});
document.addEventListener("keydown", event => {
  const target = event.target.closest("[data-file-select]");
  if (!target || !["ArrowDown", "ArrowUp", " "].includes(event.key)) return;
  const controls = [...$("content").querySelectorAll("[data-file-select]:not(:disabled)")];
  const index = controls.indexOf(target);
  if (event.key === " ") {
    event.preventDefault();
    changeSelection(target.closest("tr").dataset.filePath, { range: event.shiftKey, toggle: !event.shiftKey || event.metaKey || event.ctrlKey });
    return;
  }
  const next = controls[index + (event.key === "ArrowDown" ? 1 : -1)];
  if (!next) return;
  event.preventDefault();
  if (event.shiftKey) {
    draft().anchor ||= target.closest("tr").dataset.filePath;
    changeSelection(next.closest("tr").dataset.filePath, { range: true, toggle: event.metaKey || event.ctrlKey });
  }
  focusKey(next.dataset.key);
});

let searchPolling = false;
async function updateSearch(force = false) {
  const search = draft().search;
  if (searchPolling || !search || !force && (!search.active || route !== "browse" || power()) ||
      search.generation !== generation()) return;
  searchPolling = true;
  const offset = search.offset;
  try {
    const response = await api("/api/scan/results?offset=" + offset);
    if (draft().search !== search || response.generation !== search.generation || response.operation !== search.id) return;
    if (offset !== search.offset) return;
    const signature = JSON.stringify([offset, response.rows, response.running, response.listed, response.stats.matches]);
    if (signature === search.signature) return;
    search.signature = signature;
    search.rows = response.rows.map(path => ({ path, name: basename(path), kind: "F" }));
    search.active = response.running;
    search.matches = response.stats.matches || 0;
    search.listed = response.listed;
    search.partial = !search.active && (!response.stats.complete || search.matches > search.listed);
    if (route === "browse") renderContent();
  } catch (error) {
    fail(error);
  } finally {
    searchPolling = false;
    if (draft().search === search && offset !== search.offset) updateSearch(true);
  }
}

const filesActions = {
  folder: path => loadFolder(path),
  "folder-back": () => loadFolder(draft().back.at(-1), "back"),
  "folder-forward": () => loadFolder(draft().ahead.at(-1), "forward"),
  "browse-page": value => {
    const offset = Number(value), d = draft();
    if (d.search) { d.search.offset = offset; updateSearch(true); }
    else { d.offset = offset; d.anchor = null; renderContent(); }
  },
  "folder-up": () => loadFolder(parent(draft().path)),
  roots: () => showModal("Storage roots", "Choose shared or external storage.",
    actions(...draft().roots.map(path => button(path, "root", { value: path, key: path })))),
  root: path => { dismissModal(); return loadFolder(path); },
  sort: value => { const d = draft(); d.ascending = d.sort === value ? !d.ascending : true; d.sort = value; d.offset = 0; renderContent(); },
  "go-path": () => showModal("Go to phone path", "Open a folder or review an exact file or folder.",
    form("path", formField("Phone path", "path", "", "/sdcard/DCIM/Camera/"), "Review path")
    .replace("</form>", `${actions(button("Open folder", "open-pasted"))}</form>`)),
  "open-pasted": (_value, control) => {
    const path = control.closest("form").elements.path.value;
    dismissModal();
    if (step === "selected") navigate("browse");
    return loadFolder(path);
  },
  "copy-menu": () => showModal("Copy to Mac", "Review the selected files or paste an exact path.",
    actions(button("Review selection", "review-files", { disabled: !draft().selected.size, style: "primary" }), button("Go to path", "go-path"))),
  selection: () => {
    draft().selectionView = { query: "", sort: "name", scroll: $("content").scrollTop };
    navigate("browse", "selected");
    focusKey("selection-back");
  },
  "selection-back": returnToFolder,
  "copy-file-path": async encodedPath => {
    try {
      await navigator.clipboard.writeText(JSON.parse(encodedPath));
      announce("Phone path copied.");
    } catch {
      announce("Clipboard unavailable. Select and copy the path shown above.");
    }
  },
  "clear-selection": () => {
    draft().selected.clear();
    cancelReview();
    if (step === "selected") returnToFolder();
    else render();
  },
  search: () => showModal("Search subfolders", "Look for file names within this folder and its subfolders.", form("search",
    formField("File name contains", "query"), "Search")),
  "cancel-search": () => api("/api/scan/cancel", { id: draft().search?.id }),
  "close-search": async () => { if (draft().search?.active) await api("/api/scan/cancel", { id: draft().search.id }); draft().search = null; render(); },
  "export-search": async () => {
    const query = new URLSearchParams({ id: draft().search.id, generation: generation() });
    download("phone-search.txt", await api("/api/scan/export?" + query, undefined, true));
  },
};
const fileForms = {
  path: async ({ path }) => { dismissModal(); await beginReview({ paths: [path] }, "browse"); },
  search: async ({ query }) => {
    const bound = generation(), d = draft();
    const result = await api("/api/scan/start", { path: d.path, generation: bound, query });
    if (bound !== generation() || d !== draft()) return;
    d.search = { query, generation: bound, id: result.id, active: true, rows: [], offset: 0, listed: 0, matches: 0 };
    dismissModal(); render();
  },
};

setInterval(updateSearch, 500);
