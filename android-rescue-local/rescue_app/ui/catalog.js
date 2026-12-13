let catalogDraft = null;
let catalogFilterTimer;

const catalogVisible = () => !power() && route === "rescue" && step === "catalog";
const catalogBytes = (bytes, unknown) => (unknown && !bytes ? "Size unknown" :
  size(bytes) + (unknown ? " known" : "")) + (unknown ? ` · ${unknown} unknown` : "");

function catalogView() {
  const state = catalogDraft, page = state?.page;
  const available = page?.state === "ready" && ready();
  const ended = !ready() || state?.error || ["failed", "cancelled"].includes(page?.state);
  const categoriesText = categories.filter(([id]) => state?.categories.includes(id)).map(([, title]) => title).join(", ");
  return `<div class="page review-page catalog-page"><section class="review-sheet">
    <div class="rescue-scroll" role="region" tabindex="0" aria-label="Matching files" data-rescue-scroll="catalog">
      ${steps(2)}${intro("Choose matching files", categoriesText)}
      ${available ? catalogBrowser(state, page) :
        `<section class="panel scanning-panel">
          <h2 aria-live="polite">${escape(ended ? state?.error || page?.detail ||
            (ready() ? "Discovery stopped" : "Phone disconnected") : page?.phase || "Finding files…")}</h2>
          ${ended ? "<p>Discover files again to make a new selection.</p>" : `<progress aria-label="Finding matching files"></progress>
            <p class="item-path">${escape(page?.location || "")}</p>
            ${page?.examined == null ? "" : `<p>${number.format(page.examined)} checked · ${countText(page.matches)} found ·
              ${catalogBytes(page.known_bytes, page.unknown_sizes)} · ${page.roots_checked} locations checked</p>`}`}
        </section>`}
    </div>
    <div class="page-actions review-confirm">${button("Categories", "catalog-back", { glyph: "back" })}
      ${available ? actions(
        state.section === "selected" ? "" : button("View selected", "catalog-section", { value: "selected", disabled: !page.selected || state.busy }),
        button("Review selection", "catalog-review", { style: "primary", tail: "arrow", disabled: !page.selected || state.busy })) :
        ended ? button("Discover again", "catalog-refresh", { style: "primary", disabled: !ready() }) :
        button("Cancel discovery", "catalog-cancel", { disabled: page?.state === "cancelling" })}
    </div></section></div>`;
}

function catalogBrowser(state, page) {
  const here = state.folder;
  const browsing = state.section === "browse";
  const details = ["coverage", "exclusions"].includes(state.section);
  const root = page.roots.find(path => within(here, path));
  const up = !root || here === root ? "/" : parent(here);
  const crumbs = ["/"];
  if (root) {
    crumbs.push(root);
    for (const part of here.slice(root.length).split("/").filter(Boolean)) crumbs.push(crumbs.at(-1) + "/" + part);
  }
  const all = page.count > 0 && page.selected === page.count;
  const mixed = page.selected > 0 && !all;
  const controls = actions(
    `<label class="select-all-control" title="Applies to all matches in this discovery">
      <input type="checkbox" id="catalog-select-all" data-key="catalog-select-all"
        ${all ? " checked" : ""}${mixed ? ' data-mixed="true" aria-checked="mixed"' : ""}
        ${!page.count ? " disabled" : ""}${state.busy ? ' aria-disabled="true"' : ""}>
      <span class="select-all-track" aria-hidden="true"></span><span>Select all discovered matches</span>
    </label>`,
    ...(browsing && here !== "/" ? [button("Select matches in this folder", "catalog-folder-all", { disabled: state.busy })] : []),
    ...(browsing && page.total > 50 && page.rows.some(row => row.kind === "file" && !row.selected) ?
      [button("Select files on this page", "catalog-page-all", { style: "text", disabled: state.busy })] : []));
  const sectionTitle = { browse: here === "/" ? "Shared storage" : basename(here),
    selected: "Selected files", coverage: "Incomplete locations", exclusions: "Items skipped during discovery" };
  return `${page.partial ? notice("Discovery is incomplete", "You can review checked matches or discover again. Some files or sizes may be missing.", "warning") : ""}
    <section class="panel browser-panel catalog-browser" aria-busy="${state.busy}">
      <div class="browser-toolbar">
        <div class="browser-location">
          ${state.section !== "browse" ? button("Matching folders", "catalog-section", { value: "browse", glyph: "back" }) :
            iconButton("Up one folder", "catalog-folder", "up", { value: JSON.stringify(up), disabled: here === "/" || state.busy })}
          <div class="catalog-location"><strong>${escape(sectionTitle[state.section])}</strong>
            ${browsing && here !== "/" ? `<nav class="breadcrumbs" aria-label="Matching folder breadcrumb">
              ${crumbs.slice(0, -1).map(path => button(path === "/" ? "Storage" : basename(path), "catalog-folder", {
                value: JSON.stringify(path), key: "cat-crumb-" + JSON.stringify(path), style: "crumb", disabled: state.busy }) + icon("chevron")).join("")}
              <span aria-current="location" title="${escape(here)}">${escape(basename(here))}</span></nav>` : ""}</div>
        </div>
        ${details ? "" : `<div class="catalog-filters">
          <label class="filter-box">${icon("search")}<input id="catalog-filter" data-key="catalog-filter" aria-label="Filter this list"
            value="${escape(state.query)}" type="search" placeholder="Filter this list…" maxlength="255" autocomplete="off"></label>
          <label class="catalog-sort"><span>Sort</span><select id="catalog-sort" data-key="catalog-sort">
            <option value="name">Name</option><option value="size"${state.sort === "size" ? " selected" : ""}>Size</option>
          </select></label>
        </div>`}
      </div>
      <div class="catalog-summary"><strong aria-live="polite">${countText(page.selected)} selected${page.selected ?
        " · " + catalogBytes(page.selected_bytes, page.selected_unknown) : ""}</strong>${controls}</div>
      ${page.rows.length ? `<ul class="catalog-rows">${page.rows.map(row => details ? excludedRow(row) :
        catalogRow(row, state.busy)).join("")}</ul>` : `<p class="catalog-empty">${state.query ?
          "No names match this filter." : state.section === "selected" ? "Choose files or matching folders to build your selection." :
          "No matching files were found in this location."}</p>`}
      ${page.total > 50 ? `<div class="catalog-pagination">${actions(
        button("Previous page", "catalog-page", { value: page.offset - 50, disabled: page.offset === 0 || state.busy }),
        `<span>${page.offset + 1}–${page.offset + page.rows.length} of ${page.total}</span>`,
        button("Next page", "catalog-page", { value: page.offset + 50, disabled: page.offset + 50 >= page.total || state.busy }))}</div>` : ""}
    </section>
    <div class="catalog-secondary">${actions(
      button("Discover again", "catalog-refresh", { style: "text" }),
      ...(page.coverage_count ? [button("Incomplete locations", "catalog-section", { value: "coverage", style: "text", disabled: state.section === "coverage" })] : []),
      ...(page.exclusion_count ? [button("Skipped items", "catalog-section", { value: "exclusions", style: "text", disabled: state.section === "exclusions" })] : []))}
      <small>Discovering again clears this selection.</small></div>`;
}

function catalogRow(row, busy) {
  const folder = row.kind === "folder", checked = folder ? row.selected === row.count : row.selected;
  const whenMixed = folder && row.selected && !checked ? ' data-mixed="true" aria-checked="mixed"' : "";
  // HTML normalizes literal carriage returns even in attributes. Keep folder
  // identifiers intact in delegated actions independently of the display text.
  const key = folder ? JSON.stringify(row.path) : row.id;
  const ext = row.name.includes(".") ? row.name.split(".").at(-1).toUpperCase() : "File";
  return `<li class="catalog-row">
    <input type="checkbox" data-catalog-${row.kind}="${escape(key)}" data-key="catalog-${escape(key)}"
      aria-label="${escape(folder ? "Select matching files in " + row.path : "Select " + row.name)}"
      ${checked ? " checked" : ""}${whenMixed}${busy ? ' aria-disabled="true"' : ""}>
    ${entryIcon(folder ? "folder" : "file")}
    <div class="catalog-name">${folder ? button(row.name, "catalog-folder", { value: key, key: "open-" + key, style: "file-button", tail: "chevron", disabled: busy }) :
      `<strong>${escape(row.name)}</strong>`}
      <small>${escape(row.path)}</small></div>
    <span class="catalog-meta">${folder ? countText(row.count) + " · " + catalogBytes(row.size, row.unknown) :
      escape(ext) + " · " + (row.size == null ? "Size unknown" : size(row.size))}</span>
  </li>`;
}

function paintCatalog() {
  if (catalogVisible()) renderContent();
}

async function readCatalog(state) {
  const request = ++state.request;
  const page = await api("/api/catalog?" + new URLSearchParams({
    id: state.id, generation: state.generation, folder: state.folder,
    section: state.section, query: state.query, sort: state.sort, offset: state.offset,
  }));
  if (state !== catalogDraft || request !== state.request) return;
  state.page = page;
  state.busy = false;
  paintCatalog();
}

function retireCatalog() {
  const state = catalogDraft;
  catalogDraft = null;
  if (state?.id) api("/api/catalog/cancel", { id: state.id, generation: state.generation }).catch(() => {});
}

async function discoverCatalog() {
  retireCatalog();
  const state = catalogDraft = { categories: [...draft().categories], generation: generation(), request: 0,
    folder: "/", section: "browse", query: "", sort: "name", offset: 0 };
  navigate("rescue", "catalog");
  try {
    const { id } = await api("/api/catalog/start", { categories: state.categories, generation: state.generation });
    if (state !== catalogDraft) {
      await api("/api/catalog/cancel", { id, generation: state.generation });
      return;
    }
    state.id = id;
    while (state === catalogDraft) {
      await readCatalog(state);
      if (["ready", "failed", "cancelled"].includes(state.page?.state)) return;
      await new Promise(resolve => setTimeout(resolve, 350));
    }
  } catch (error) {
    if (state !== catalogDraft) return;
    state.error = error.message;
    paintCatalog();
  }
}

async function updateCatalog(state, changes) {
  Object.assign(state, changes, { busy: true });
  paintCatalog();
  try {
    await readCatalog(state);
  } catch (error) {
    if (state !== catalogDraft) return;
    state.error = error.message;
    state.page = null;
    state.busy = false;
    paintCatalog();
  }
}

async function pickCatalog(scope, checked) {
  const state = catalogDraft;
  if (!state?.id || state.busy || state.page?.state !== "ready") return;
  state.busy = true;
  paintCatalog();
  let failure;
  try {
    await api("/api/catalog/select", { id: state.id, generation: state.generation,
      revision: state.page.revision, ...scope, checked });
  } catch (error) {
    failure = error;
  }
  if (state !== catalogDraft) return;
  await updateCatalog(state, {});
  if (state.section === "selected" && state.offset >= state.page?.total && state.offset) {
    await updateCatalog(state, { offset: Math.max(0, state.offset - 50) });
  }
  if (failure) throw failure;
}

document.addEventListener("input", event => {
  if (event.target.id !== "catalog-filter" || !catalogDraft) return;
  const state = catalogDraft, query = event.target.value;
  clearTimeout(catalogFilterTimer);
  catalogFilterTimer = setTimeout(() => {
    if (state === catalogDraft && catalogVisible() && $("catalog-filter")?.value === query)
      updateCatalog(state, { query, offset: 0 });
  }, 180);
});

document.addEventListener("change", event => {
  const control = event.target, state = catalogDraft;
  if (!state) return;
  if (control.id === "catalog-sort") updateCatalog(state, { sort: control.value, offset: 0 });
  if (control.id === "catalog-select-all") {
    if (state.busy) {
      control.checked = state.page.selected === state.page.count;
      control.indeterminate = control.hasAttribute("data-mixed");
    } else {
      pickCatalog({ folder: "/" }, control.checked).catch(fail);
    }
    return;
  }
  if (!("catalogFile" in control.dataset || "catalogFolder" in control.dataset)) return;
  const scope = "catalogFile" in control.dataset ? { file: Number(control.dataset.catalogFile) } :
    { folder: JSON.parse(control.dataset.catalogFolder) };
  const row = state.page?.rows.find(item => item.id === scope.file && "file" in scope || item.path === scope.folder);
  if (state.busy && row) {
    control.checked = row.kind === "folder" ? row.selected === row.count : row.selected;
    control.indeterminate = control.hasAttribute("data-mixed");
    return;
  }
  pickCatalog(scope, control.checked).catch(fail);
});

const catalogActions = {
  "discover-categories": () => {
    if (catalogDraft?.generation === generation()) {
      navigate("rescue", "catalog");
      if (catalogDraft.page?.state === "ready") return updateCatalog(catalogDraft, {});
      return;
    }
    return discoverCatalog();
  },
  "catalog-back": () => navigate("rescue", "choose"),
  "catalog-refresh": discoverCatalog,
  "catalog-cancel": async () => {
    const state = catalogDraft;
    if (!state?.id) {
      retireCatalog();
      navigate("rescue", "choose");
      return;
    }
    state.page = { ...state.page, state: "cancelling" };
    paintCatalog();
    await api("/api/catalog/cancel", { id: state.id, generation: state.generation });
  },
  "catalog-folder": folder => updateCatalog(catalogDraft, { folder: JSON.parse(folder), section: "browse", query: "", offset: 0 }),
  "catalog-section": section => updateCatalog(catalogDraft, { section, query: "", offset: 0 }),
  "catalog-page": offset => updateCatalog(catalogDraft, { offset: Number(offset) }),
  "catalog-folder-all": () => pickCatalog({ folder: catalogDraft.folder }, true),
  "catalog-page-all": () => pickCatalog({ files: catalogDraft.page.rows.filter(row => row.kind === "file").map(row => row.id) }, true),
  "catalog-review": () => beginReview({ catalog: { id: catalogDraft.id, revision: catalogDraft.page.revision } }, "catalog"),
};
