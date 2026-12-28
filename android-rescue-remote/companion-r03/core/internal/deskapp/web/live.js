"use strict";
// R0.10 live files: browse, preview, download with receipts and, after the
// phone's owner allows it, upload and manage files. The phone decides
// every request; this page only asks. Names are inserted as text only.
let live = null; // { job, device, manage, scope, path, entries, sel, clip, view, listed }
const TRANSFER = { queued: "Waiting", running: "In progress", done: "Done", failed: "Failed", cancelled: "Cancelled" };
const timeOnly = (ms) => new Date(ms).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
const q = (o) => new URLSearchParams(o).toString();

async function openLive(device, manage) {
  try {
    const r = await api(`/api/devices/${device}/live`, { manage });
    showLive(r.id, device);
  } catch (e) { alert(e.message); }
  refresh();
}

function showLive(job, device) {
  if (!live || live.job !== job) {
    live = { job, device, manage: false, scope: "", path: "", entries: [], sel: new Set(), clip: null, view: null, listed: false, hits: null };
    // A new session starts clean: no filter, message, preview or old list.
    $("#live-q").value = "";
    $("#live-type").value = "all";
    $("#live-all").checked = false;
    liveMsg("");
    $("#live-preview").hidden = true;
    $("#live-list").replaceChildren();
    $("#live-crumbs").replaceChildren();
  }
  $("#live").hidden = false;
  $("#live").scrollIntoView({ behavior: "smooth" });
  liveTick();
}

function liveMsg(text, cls) { say($("#live-msg"), text || "", cls); }

async function liveTick() {
  if (!live) return;
  let v;
  try { v = await api(`/api/live/${live.job}`); } catch (e) { return; }
  if (!live || v.job !== live.job) return;
  const was = live.view;
  live.view = v;
  live.manage = v.manage;
  const dev = state.devices.find((d) => d.id === v.device);
  $("#live-h").textContent = `Files on ${dev ? dev.name : "the phone"}`;
  const writable = v.write.length > 0;
  const perm = $("#live-perm");
  if (writable) {
    perm.textContent = `Changes allowed until ${timeOnly(v.write_until)}`;
    perm.className = "pill write";
  } else {
    perm.textContent = v.manage && v.phase !== "live" ? "Waiting for approval" : "Read only";
    perm.className = "pill" + (v.manage && v.phase !== "live" ? " paused" : "");
  }
  const st = [];
  if (v.phase === "live") st.push(v.path === "relay" ? "Connected through a relay" : "Connected directly");
  else if (v.phase === "waiting" && v.manage) st.push("Asked the phone's owner. Nothing changes unless they allow it on the phone.");
  else st.push(PHASES[v.phase] || v.phase);
  if (v.reason && v.phase !== "live") st.push(v.reason);
  if (v.changes) st.push(`${v.changes} change${v.changes > 1 ? "s" : ""} made`);
  $("#live-status").textContent = st.join(" · ");
  $("#live-manage").hidden = !writable;
  $("#live-ask").hidden = writable || v.manage || v.phase !== "live";
  const terminal = ["complete", "stopped", "removed", "cancelled", "failed"].includes(v.phase);
  $("#live-close").textContent = terminal ? "Close" : "End session";
  renderSpace(v);
  renderTransfers(v);
  $("#live-receipts").textContent = v.receipts && v.transfers.length ? `Receipts with SHA-256 checksums: ${v.receipts}` : "";
  const doneUp = v.transfers.filter((t) => t.kind === "upload" && t.state === "done").length;
  const grew = was && doneUp > (live.doneUp || 0);
  live.doneUp = doneUp;
  const busy = $("#ask").open || live.sel.size > 0 || live.hits;
  if (v.phase === "live" && (!live.listed || (was && was.phase !== "live") || (grew && !busy))) {
    live.listed = true;
    await liveList();
  } else if (v.phase !== "live") {
    live.listed = false;
    if (!live.entries.length) {
      $("#live-list").replaceChildren();
      say($("#live-list"), v.manage ? "Files appear here when the owner allows changes and the phone connects." : "Files appear here when the phone connects. This can take until its next check-in.");
    }
  }
  renderToolbar();
}

function renderSpace(v) {
  const box = $("#live-space");
  box.replaceChildren();
  for (const sc of v.scopes) {
    const sp = (v.space || {})[sc];
    const row = document.createElement("div");
    row.className = "space-row";
    const name = document.createElement("span");
    name.className = "space-name";
    name.textContent = sc;
    const tag = document.createElement("span");
    const w = v.write.includes(sc);
    tag.className = "tag" + (w ? " write" : "");
    tag.textContent = w ? "can change" : "read only";
    row.append(name, tag);
    if (sp && sp.total > 0 && sp.free >= 0) {
      const bar = document.createElement("progress");
      bar.max = sp.total; bar.value = sp.total - sp.free;
      bar.setAttribute("aria-label", `${sc} storage used`);
      const t = document.createElement("span");
      t.className = "facts";
      t.textContent = `${size(sp.free)} free of ${size(sp.total)}`;
      row.append(bar, t);
    }
    box.append(row);
  }
  if (v.space_error && v.phase === "live") { const p = document.createElement("p"); p.className = "facts"; p.textContent = "Storage size is not available from this phone."; box.append(p); }
}

function crumbs() {
  const nav = $("#live-crumbs");
  nav.replaceChildren();
  const add = (label, scope, p) => {
    const b = document.createElement("button");
    b.className = "link"; b.textContent = label;
    b.onclick = () => { live.scope = scope; live.path = p; live.hits = null; liveList(); };
    nav.append(b);
  };
  add("All folders", "", "");
  if (!live.scope) return;
  add(live.scope, live.scope, "");
  let acc = "";
  for (const part of live.path.split("/").filter(Boolean)) {
    acc = acc ? `${acc}/${part}` : part;
    const sep = document.createElement("span"); sep.textContent = "›"; sep.className = "sep"; nav.append(sep);
    add(part, live.scope, acc);
  }
}

async function liveList() {
  if (!live) return;
  live.sel.clear();
  live.hits = null;
  $("#live-all").checked = false;
  crumbs();
  if (!live.scope) {
    live.entries = (live.view ? live.view.scopes : []).map((s) => ({ name: s, dir: true, size: 0, mtime: 0, scopeRoot: true }));
    drawLive();
    return;
  }
  say($("#live-list"), "Reading the folder …");
  try {
    const r = await api(`/api/live/${live.job}/list?${q({ scope: live.scope, path: live.path })}`);
    live.entries = r.entries;
    drawLive(r.truncated);
  } catch (e) { say($("#live-list"), e.message, "error"); }
}

function full(e) { return e.scope ? e.path : (live.path ? `${live.path}/${e.name}` : e.name); }
function keyOf(e) { return JSON.stringify([e.scope || live.scope, full(e)]); }

function drawLive(truncated) {
  const list = $("#live-list");
  list.replaceChildren();
  const flt = $("#live-type").value, needle = $("#live-q").value.trim().toLowerCase();
  const src = live.hits || live.entries;
  const shown = src.filter((e) => {
    if (!live.hits && needle && !e.name.toLowerCase().includes(needle)) return false;
    return e.dir || flt === "all" || (EXT[flt] && EXT[flt].test(e.name));
  });
  if (live.hits) {
    const h = document.createElement("p"); h.className = "facts";
    h.textContent = `${live.hits.length} match${live.hits.length === 1 ? "" : "es"} for “${$("#live-q").value.trim()}”${live.hitsComplete ? "" : " (first results; narrow the search for more)"}`;
    list.append(h);
  }
  for (const e of shown) {
    const row = document.createElement("div");
    row.className = "file-row";
    const c = document.createElement("input");
    c.type = "checkbox";
    c.setAttribute("aria-label", `Select ${e.name}`);
    const k = keyOf(e);
    c.checked = live.sel.has(k);
    c.disabled = !!e.scopeRoot;
    c.onchange = () => { c.checked ? live.sel.add(k) : live.sel.delete(k); renderToolbar(); };
    const icon = document.createElement("span");
    icon.className = "icon " + (e.dir ? "dir" : kindOf(e.name));
    icon.setAttribute("aria-hidden", "true");
    const name = document.createElement(e.dir ? "button" : "span");
    name.className = e.dir ? "link name" : "name";
    name.textContent = live.hits ? `${e.scope}/${e.path}` : e.name;
    if (e.dir) name.onclick = () => {
      if (e.scopeRoot) { live.scope = e.name; live.path = ""; } else if (live.hits) { live.scope = e.scope; live.path = e.path; } else { live.path = full(e); }
      liveList();
    };
    const meta = document.createElement("span");
    meta.className = "size";
    meta.textContent = e.dir ? "" : `${size(e.size)}${e.mtime > 0 ? " · " + new Date(e.mtime / 1e6).toLocaleDateString() : ""}`;
    row.append(c, icon, name, meta);
    if (!e.dir && /\.(jpe?g|png|gif|webp|bmp|txt|md|csv|log|json)$/i.test(e.name)) {
      const pv = document.createElement("button");
      pv.className = "link"; pv.textContent = "Preview";
      pv.onclick = () => preview(e.scope || live.scope, full(e), e.name);
      row.append(pv);
    }
    list.append(row);
  }
  if (!shown.length) {
    const p = document.createElement("p"); p.className = "empty";
    p.textContent = src.length ? "Nothing here matches the filter." : live.scope ? "This folder is empty." : "No folders are shared.";
    list.append(p);
  }
  if (truncated) { const p = document.createElement("p"); p.className = "facts"; p.textContent = "This folder is very large; only the first entries are shown. Use search to find a file."; list.append(p); }
  renderToolbar();
}

function kindOf(n) {
  for (const k of ["photos", "videos", "documents", "audio"]) if (EXT[k].test(n)) return k;
  return "file";
}

function selected() {
  const all = live.hits || live.entries;
  return [...live.sel].map((k) => JSON.parse(k)).map(([scope, p]) => {
    const e = all.find((x) => (x.scope || live.scope) === scope && full(x) === p);
    return { scope, path: p, dir: e ? e.dir : false, size: e ? e.size : 0, name: p.split("/").pop() };
  });
}

function renderToolbar() {
  if (!live) return;
  const sel = live.sel.size ? selected() : [];
  const connected = live.view && live.view.phase === "live";
  const files = sel.filter((s) => !s.dir);
  const w = live.view && live.view.write.includes(live.scope);
  const inScope = !!live.scope && !live.hits;
  $("#live-dl").disabled = !connected || files.length === 0;
  $("#live-dl").textContent = files.length ? `Download ${files.length} file${files.length > 1 ? "s" : ""}` : "Download selected";
  $("#live-search").disabled = !connected || !$("#live-q").value.trim();
  $("#live-up").disabled = $("#live-mkdir").disabled = !connected || !inScope || !w;
  $("#live-rename").disabled = !connected || sel.length !== 1 || !live.view.write.includes(sel[0].scope);
  $("#live-copy").disabled = !connected || files.length === 0 || files.length !== sel.length;
  $("#live-cut").disabled = $("#live-trash").disabled = !connected || sel.length === 0 || sel.some((s) => !live.view.write.includes(s.scope));
  const p = $("#live-paste");
  p.hidden = !live.clip;
  if (live.clip) {
    p.textContent = `${live.clip.op === "copy" ? "Copy" : "Move"} ${live.clip.items.length} here`;
    p.disabled = !connected || !inScope || !w;
  }
}

function ask({ title, text, value, check, ok }) {
  return new Promise((resolve) => {
    const d = $("#ask");
    $("#ask-title").textContent = title;
    $("#ask-text").textContent = text || "";
    const inp = $("#ask-input");
    inp.hidden = value === undefined;
    inp.value = value || "";
    $("#ask-check-row").hidden = !check;
    $("#ask-check").checked = false;
    $("#ask-check-text").textContent = check || "";
    $("#ask-ok").textContent = ok || "OK";
    $("#ask-ok").className = /trash/i.test(ok || "") ? "danger" : "primary";
    d.onclose = () => resolve(d.returnValue === "ok" ? { value: inp.value.trim(), check: $("#ask-check").checked } : null);
    d.returnValue = "";
    d.showModal();
    if (!inp.hidden) { inp.focus(); inp.select(); }
  });
}

async function liveOp(body) {
  return api(`/api/live/${live.job}/op`, body);
}

async function preview(scope, p, name) {
  const box = $("#live-preview");
  box.hidden = false;
  $("#live-preview-name").textContent = `${scope}/${p}`;
  const img = $("#live-preview-img"), txt = $("#live-preview-text"), msg = $("#live-preview-msg");
  img.hidden = txt.hidden = true;
  msg.textContent = "Loading preview …";
  const url = `/api/live/${live.job}/preview?${q({ scope, path: p })}`;
  try {
    const r = await fetch(url);
    if (!r.ok) { const j = await r.json().catch(() => ({})); throw new Error(j.error || "No preview."); }
    const ct = r.headers.get("Content-Type") || "";
    if (ct.startsWith("image/")) {
      const b = await r.blob();
      img.src = URL.createObjectURL(b);
      img.alt = `Preview of ${name}`;
      img.hidden = false;
    } else {
      const t = await r.text();
      txt.textContent = t.length > 20000 ? t.slice(0, 20000) + "\n…" : t;
      txt.hidden = false;
    }
    msg.textContent = "Preview only. Nothing is saved on this Mac until you download it.";
  } catch (e) { msg.textContent = e.message; }
  box.scrollIntoView({ behavior: "smooth", block: "nearest" });
}

function renderTransfers(v) {
  const box = $("#live-transfers");
  box.replaceChildren();
  if (!v.transfers.length) { const p = document.createElement("p"); p.className = "empty"; p.textContent = "No transfers yet."; box.append(p); return; }
  const counts = { done: 0, failed: 0, active: 0 };
  for (const t of v.transfers) counts[t.state === "done" ? "done" : t.state === "failed" ? "failed" : ["queued", "running"].includes(t.state) ? "active" : "x"]++;
  const sum = document.createElement("p");
  sum.className = "facts";
  sum.textContent = [`${counts.done} done`, counts.active ? `${counts.active} in the queue` : "", counts.failed ? `${counts.failed} failed` : ""].filter(Boolean).join(" · ");
  box.append(sum);
  if (counts.failed > 1) {
    const b = document.createElement("button");
    b.className = "soft"; b.textContent = "Retry all failed";
    b.onclick = async () => { for (const t of v.transfers.filter((x) => x.state === "failed")) await api(`/api/live/${live.job}/transfers/${t.id}/retry`, {}).catch(() => {}); liveTick(); };
    box.append(b);
  }
  for (const t of v.transfers.slice().reverse().slice(0, 200)) {
    const row = document.createElement("div");
    row.className = `transfer ${t.state}`;
    const head = document.createElement("div");
    head.className = "transfer-head";
    const n = document.createElement("span");
    n.className = "name";
    n.textContent = `${t.kind === "upload" ? "↑ To phone" : "↓ To Mac"} · ${t.kind === "upload" ? `${t.scope}/${t.path ? t.path + "/" : ""}${t.final || t.name}` : `${t.scope}/${t.path}`}`;
    const s = document.createElement("span");
    s.className = "state";
    s.textContent = TRANSFER[t.state] || t.state;
    head.append(n, s);
    row.append(head);
    if (t.state === "running" || t.state === "queued") {
      const bar = document.createElement("progress");
      bar.max = Math.max(t.size, 1); bar.value = t.bytes;
      bar.setAttribute("aria-label", `Progress of ${t.name}`);
      row.append(bar);
    }
    const info = document.createElement("p");
    info.className = "facts";
    const parts = [];
    if (t.size) parts.push(t.state === "done" ? size(t.size) : `${size(t.bytes)} of ${size(t.size)}`);
    if (t.state === "done" && t.verified) parts.push(`verified, SHA-256 ${t.sha256.slice(0, 12)}…`);
    if (t.state === "done" && t.kind === "download" && t.saved_as) parts.push(`saved as ${t.saved_as}`);
    if (t.state === "done" && t.kind === "upload" && t.final && t.final !== t.name) parts.push(`saved as “${t.final}” (the name was taken)`);
    if (t.trashed) parts.push(`the old file is in the phone's trash`);
    if (t.error) parts.push(t.error);
    info.textContent = parts.join(" · ");
    row.append(info);
    const acts = document.createElement("div");
    acts.className = "row small tight";
    if (t.state === "queued" || t.state === "running") {
      const b = document.createElement("button"); b.className = "link"; b.textContent = "Cancel";
      b.onclick = () => api(`/api/live/${live.job}/transfers/${t.id}/cancel`, {}).then(liveTick).catch((e) => alert(e.message));
      acts.append(b);
    }
    if (t.state === "failed" || t.state === "cancelled") {
      const b = document.createElement("button"); b.className = "link"; b.textContent = "Retry";
      b.onclick = () => api(`/api/live/${live.job}/transfers/${t.id}/retry`, {}).then(liveTick).catch((e) => alert(e.message));
      acts.append(b);
    }
    if (acts.children.length) row.append(acts);
    box.append(row);
  }
}

async function uploadFiles(files) {
  const names = new Set(live.entries.filter((e) => !e.dir).map((e) => e.name));
  const clash = [...files].filter((f) => names.has(f.name));
  let replace = false;
  if (clash.length) {
    const a = await ask({ title: `${clash.length} file${clash.length > 1 ? "s" : ""} already exist${clash.length > 1 ? "" : "s"} here`,
      text: "By default both are kept: the new file gets a name like “photo (1).jpg”.",
      check: "Replace them instead. The old files are moved to the phone's trash, not erased.", ok: "Upload" });
    if (!a) return;
    replace = a.check;
  }
  let n = 0;
  for (const f of files) {
    liveMsg(`Preparing ${f.name} on this Mac …`);
    try {
      const r = await fetch(`/api/live/${live.job}/upload?${q({ scope: live.scope, path: live.path, name: f.name, size: f.size, replace: replace ? "1" : "0" })}`, { method: "POST", body: f });
      const j = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(j.error || "Upload failed");
      n++;
    } catch (e) { liveMsg(`${f.name}: ${e.message}`, "error"); return; }
  }
  liveMsg(`${n} file${n > 1 ? "s" : ""} queued. Each is checked with SHA-256 on the phone before it appears.`);
  liveTick();
}

$("#live-close").onclick = async () => {
  if (!live) return;
  const v = live.view;
  const active = v && v.transfers.some((t) => t.state === "running" || t.state === "queued");
  if (active && !(await ask({ title: "End this session?", text: "Transfers still in the queue stop. Finished files stay where they are.", ok: "End session" }))) return;
  try { await api(`/api/live/${live.job}/close`, {}); } catch (e) { /* already ended */ }
  live = null;
  $("#live").hidden = true;
  refresh();
};
$("#live-type").onchange = () => drawLive();
$("#live-q").oninput = () => { live && (live.hits = null); drawLive(); };
$("#live-search").onclick = async () => {
  const needle = $("#live-q").value.trim();
  if (!needle) return;
  say($("#live-list"), "Searching subfolders …");
  try {
    const r = await api(`/api/live/${live.job}/search?${q({ q: needle, scope: live.scope, path: live.path })}`);
    live.hits = r.hits;
    live.hitsComplete = r.complete;
    live.sel.clear();
    drawLive();
  } catch (e) { say($("#live-list"), e.message, "error"); }
};
$("#live-all").onchange = () => {
  const on = $("#live-all").checked;
  for (const c of $("#live-list").querySelectorAll("input[type=checkbox]:not(:disabled)")) { c.checked = on; c.onchange(); }
};
$("#live-dl").onclick = async () => {
  const items = selected().filter((s) => !s.dir).map((s) => ({ Scope: s.scope, Path: s.path, Size: s.size }));
  try {
    await api(`/api/live/${live.job}/download`, { items });
    liveMsg(`${items.length} file${items.length > 1 ? "s" : ""} queued for download. Each is verified with SHA-256; existing files on this Mac are never replaced.`);
  } catch (e) { liveMsg(e.message, "error"); }
  liveTick();
};
$("#live-ask").onclick = async () => {
  if (!live) return;
  const device = live.view.device;
  // One window at a time on the phone: end the read-only session first.
  try { await api(`/api/live/${live.job}/close`, {}); } catch (e) { /* already ended */ }
  live = null;
  openLive(device, true);
};
$("#live-up").onclick = () => $("#live-file").click();
$("#live-file").onchange = () => { const f = [...$("#live-file").files]; $("#live-file").value = ""; if (f.length) uploadFiles(f); };
$("#live-mkdir").onclick = async () => {
  const a = await ask({ title: "New folder", text: `In ${live.scope}${live.path ? "/" + live.path : ""}`, value: "New folder", ok: "Create" });
  if (!a || !a.value) return;
  try { await liveOp({ op: "mkdir", scope: live.scope, path: live.path, name: a.value }); liveMsg(`Created “${a.value}”.`); } catch (e) { liveMsg(e.message, "error"); }
  liveList();
};
$("#live-rename").onclick = async () => {
  const [s] = selected();
  const a = await ask({ title: "Rename", text: `${s.scope}/${s.path}`, value: s.name, ok: "Rename" });
  if (!a || !a.value || a.value === s.name) return;
  try { await liveOp({ op: "rename", scope: s.scope, path: s.path, name: a.value }); liveMsg(`Renamed to “${a.value}”.`); } catch (e) { liveMsg(e.message, "error"); }
  liveList();
};
const clip = (op) => { live.clip = { op, items: selected() }; liveMsg(`${live.clip.items.length} selected. Open the destination folder and choose ${op === "copy" ? "Copy" : "Move"} here.`); renderToolbar(); };
$("#live-copy").onclick = () => clip("copy");
$("#live-cut").onclick = () => clip("move");
$("#live-paste").onclick = async () => {
  const c = live.clip;
  let done = 0, renamed = 0;
  for (const it of c.items) {
    try {
      const r = await liveOp({ op: c.op, scope: it.scope, path: it.path, dst_scope: live.scope, dst_path: live.path, name: it.name });
      done++;
      if (r.name && r.name !== it.name) renamed++;
    } catch (e) { liveMsg(`${it.name}: ${e.message}`, "error"); break; }
  }
  if (done === c.items.length) {
    liveMsg(`${c.op === "copy" ? "Copied" : "Moved"} ${done} item${done > 1 ? "s" : ""}${renamed ? `; ${renamed} got a new name because the name was taken` : ""}.`);
    live.clip = null;
  }
  liveList();
};
$("#live-trash").onclick = async () => {
  const sel = selected();
  const a = await ask({ title: `Move ${sel.length} item${sel.length > 1 ? "s" : ""} to the trash?`,
    text: "They go to the “.Android Rescue trash” folder inside the same phone folder, dated, so they can be put back. Nothing is erased.", ok: "Move to trash" });
  if (!a) return;
  let done = 0;
  for (const s of sel) {
    try { await liveOp({ op: "trash", scope: s.scope, path: s.path }); done++; } catch (e) { liveMsg(`${s.name}: ${e.message}`, "error"); break; }
  }
  if (done === sel.length) liveMsg(`Moved ${done} item${done > 1 ? "s" : ""} to the phone's trash.`);
  liveList();
};
$("#live-preview-close").onclick = () => { $("#live-preview").hidden = true; const i = $("#live-preview-img"); if (i.src.startsWith("blob:")) URL.revokeObjectURL(i.src); i.removeAttribute("src"); };
