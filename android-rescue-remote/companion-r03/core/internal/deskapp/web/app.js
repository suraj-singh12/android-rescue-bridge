"use strict";
// R0.7–R0.10 desktop evaluation app. Plain DOM, no external code. All text is
// inserted with textContent; phone-provided names are never parsed as HTML.
const $ = (s, el = document) => el.querySelector(s);
const STATES = {
  online: "Online", offline: "Offline", serving: "Reachable now", paused: "Paused on phone",
  restricted: "Needs attention", off: "Ongoing recovery off", removed: "Removed by phone", unknown: "Waiting for first check-in",
};
const PHASES = {
  waiting: "Waiting for the phone", connecting: "Connecting directly", listing: "Reading folder list",
  choosing: "Choose files", live: "Connected", copying: "Copying and verifying", fallback: "Slow mailbox copy", complete: "Complete", stopped: "Stopped on the phone",
  removed: "Phone removed this computer", paused: "Paused", cancelled: "Cancelled", failed: "Could not continue",
};
const FILTERS = { photos: "Photos", videos: "Videos", documents: "Documents", audio: "Audio", all: "Everything", selected: "Selected files", browse: "Browse", live: "Live files" };
let state = { devices: [], jobs: [], saved: {}, sync: {} };
const when = (ms) => new Date(ms).toLocaleString([], { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });
const KIND = { recover: null, backup: "Keep a copy", restore: "From saved copy", manage: "Manage files" };
const open = new Set();

async function api(path, body) {
  const r = await fetch(path, body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.error || "Request failed");
  return j;
}
const ago = (ms) => {
  if (!ms) return "never";
  const s = Math.round((Date.now() - ms) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.round(s / 60)} min ago`;
  if (s < 86400) return `${Math.round(s / 3600)} h ago`;
  return new Date(ms).toLocaleString();
};
const size = (b) => b < 1024 ? `${b} B` : b < 1 << 20 ? `${(b / 1024).toFixed(1)} KB` : b < 1 << 30 ? `${(b / 1048576).toFixed(1)} MB` : `${(b / 1073741824).toFixed(2)} GB`;
function say(el, text, cls) { el.textContent = text; el.className = cls || ""; }

function renderDevices() {
  const box = $("#devices");
  $("#no-devices").hidden = state.devices.length > 0;
  for (const d of state.devices) {
    let card = box.querySelector(`[data-id="${d.id}"]`);
    if (!card) {
      card = $("#device-t").content.firstElementChild.cloneNode(true);
      card.dataset.id = d.id;
      $(".quick", card).onclick = () => newJob(d.id, $(".filter", card).value, $(".fb", card).checked);
      $(".live-open", card).onclick = () => openLive(d.id, false);
      $(".manage-open", card).onclick = () => openLive(d.id, true);
      $(".forget", card).onclick = () => forget(d.id, d.name);
      $(".from-saved", card).onclick = () => openBrowse(d.id, d.name);
      $(".sync-now", card).onclick = () => syncNow(d.id);
      $(".sync-unlink", card).onclick = () => syncUnlink(d.id);
      const saveBackup = () => api(`/api/devices/${d.id}/backup`, {
        enabled: $(".bk-on", card).checked, every_hours: +$(".bk-every", card).value, limit_gb: +$(".bk-limit", card).value,
      }).catch((e) => alert(e.message));
      for (const s of [".bk-on", ".bk-every", ".bk-limit"]) $(s, card).onchange = saveBackup;
      $(".bk-on", card).checked = d.backup.enabled;
      $(".bk-every", card).value = d.backup.every_hours || 24;
      $(".bk-limit", card).value = d.backup.limit_gb || 0;
      box.append(card);
    }
    $(".name", card).textContent = d.name;
    $(".seen", card).textContent = `Last seen ${ago(d.last_seen)}` + (d.next_expected ? ` · next check about ${new Date(d.next_expected).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}` : "");
    const pill = $(".pill", card);
    pill.textContent = STATES[d.state] || d.state;
    pill.className = `pill ${d.state}`;
    $(".explain", card).textContent = d.mailbox === "ok" ? d.explain : "This Mac cannot reach the mailbox right now. Check the internet connection; requests will be sent when it returns.";
    const p = d.presence;
    const facts = [];
    if (p) {
      if (p.battery >= 0) facts.push(`Battery ${p.battery}%${p.charging ? " · charging" : ""}`);
      if (p.network) facts.push(p.network === "wifi" ? "Wi‑Fi" : p.network === "cellular" ? "Mobile data" : "Network");
      if (p.folders) facts.push(`${p.folders} authorised folder${p.folders > 1 ? "s" : ""}`);
      if (p.until) facts.push(`Permission until ${new Date(p.until).toLocaleDateString()}`);
      if (d.instant) facts.push("Instant wake on");
      else if (p.fast) facts.push("Fast checks while charging");
      if (p.fallback) facts.push("Mailbox fallback allowed");
    }
    if (d.source === "r06-import") facts.push("Imported from R0.6");
    $(".facts", card).textContent = facts.join(" · ");
    $(".folder", card).textContent = `Saved under ${d.folder}`;
    const usable = !["removed", "off"].includes(d.state);
    $(".quick", card).disabled = $(".live-open", card).disabled = $(".manage-open", card).disabled = !usable;
    renderSavedBlock(card, d);
    renderSync(card, d);
  }
  for (const card of [...box.children]) if (!state.devices.some((d) => d.id === card.dataset.id)) card.remove();
}

function renderSavedBlock(card, d) {
  const block = $(".saved-block", card);
  const sv = d.saved;
  const on = state.saved && state.saved.enabled;
  block.hidden = !state.saved || !state.saved.available;
  const line = $(".saved-line", card), warn = $(".saved-warn", card);
  const parts = [];
  if (!on) parts.push("Saved copies are off. Turn them on below to recover files even if the phone stops working.");
  else if ((!sv || !sv.last) && !(d.backup && d.backup.enabled)) parts.push("No saved copy yet. Turn on “Keep a copy on this Mac automatically” under Keep a copy and settings.");
  else if (!sv || !sv.last) parts.push("No saved copy yet. The next automatic copy creates one.");
  else {
    parts.push(`Last saved copy ${when(sv.last)} · ${sv.files} files · ${size(sv.bytes)}`);
    if (sv.last_verified) parts.push(`test recovery passed ${ago(sv.last_verified)}`);
    if (state.saved.offmac) parts.push(sv.offmac_last ? `also kept away from this Mac ${ago(sv.offmac_last)}` : "not yet copied away from this Mac");
  }
  if (sv && sv.busy) parts.push(sv.busy + " …");
  line.textContent = parts.join(" · ");
  const w = [];
  if (sv && sv.partial) w.push(`The last copy was interrupted: ${sv.pending} files are not saved yet and will be copied next time.`);
  if (sv && sv.failed) w.push(`${sv.failed} file${sv.failed > 1 ? "s" : ""} could not be copied (the phone did not allow it or the file changed while copying).`);
  if (sv && sv.unusual) w.push("Many files changed or disappeared on the phone at once. The saved copy from before is kept until you decide, and automatic clean-up is paused.");
  if (sv && sv.error) w.push(sv.error);
  if (sv && sv.offmac_error) w.push("Copy away from this Mac: " + sv.offmac_error);
  warn.hidden = w.length === 0;
  warn.textContent = w.join(" ");
  warn.className = "saved-warn facts" + (sv && (sv.error || sv.offmac_error) ? " error" : "");
  $(".from-saved", card).hidden = !(on && sv && sv.last);
}

const duration = (s) => s < 90 ? "about a minute" : s < 5400 ? `about ${Math.round(s / 60)} min` : `about ${Math.round(s / 3600)} h`;

// R0.12: set up by the phone's owner on the phone; nothing to type here.
function renderSync(card, d) {
  const box = $(".sync", card);
  const g = state.sync || {};
  const v = d.synced;
  box.hidden = !g.available || !v || !v.linked;
  if (box.hidden) return;
  const st = $(".sync-status", card);
  const parts = [v.explain];
  if (v.connected && v.need_bytes > 0) {
    parts.push(`${size(v.need_bytes)} left`);
    if (v.rate > 0) parts.push(`${size(v.rate)}/s`);
    if (v.eta_s > 0) parts.push(`${duration(v.eta_s)} left`);
  }
  if (v.last_sync) parts.push(`last complete ${ago(v.last_sync)}`);
  st.textContent = parts.join(" · ");
  const bar = $(".sync-bar", card);
  bar.hidden = !(v.total_bytes > 0 && v.need_bytes > 0);
  if (!bar.hidden) bar.value = Math.round(1000 * (1 - v.need_bytes / v.total_bytes));
  const list = $(".sync-folders", card);
  list.replaceChildren();
  for (const f of v.folders || []) {
    const li = document.createElement("li");
    li.className = "facts";
    const what = f.state === "copying" ? `receiving, ${f.need_files} file${f.need_files === 1 ? "" : "s"} (${size(f.need_bytes)}) to go`
      : f.state === "up to date" ? `up to date, ${f.files} files (${size(f.bytes)})`
      : f.state === "waiting" ? (f.files ? `${f.files} files as of the last synchronisation` : "waiting for the first synchronisation")
      : (f.problem || "needs attention");
    li.textContent = `${f.label || "Folder"}: ${what}`;
    const path = document.createElement("span");
    path.className = "path";
    path.textContent = f.folder || "";
    li.append(document.createElement("br"), path);
    list.append(li);
  }
  const busy = v.request === "requested" || v.request === "syncing";
  $(".sync-now", card).disabled = busy || v.connected;
  $(".sync-now", card).textContent = busy ? "Asked the phone" : "Synchronise now";
  const tech = [`Built-in Syncthing engine. Phone ${v.phone || "?"}…, this Mac ${g.mac_id || "?"}…`,
    v.connected ? (v.slow ? "connected through a Syncthing relay" : "connected directly") : "not connected",
    v.request ? `last request: ${v.request}${v.request_reason ? ` (${v.request_reason})` : ""} ${ago(v.request_at)}` : ""];
  $(".sync-tech", card).textContent = tech.filter(Boolean).join(" · ");
}

async function syncNow(id, why) {
  try { await api(`/api/devices/${id}/sync/now`, { why: why || "owner" }); } catch (e) { alert(e.message); }
  refresh();
}
async function syncUnlink(id) {
  if (!confirm("Stop receiving synchronised files from this phone? Files already here and saved copies stay. The phone's owner can turn synchronisation on again on the phone.")) return;
  try { const r = await api(`/api/devices/${id}/sync/unlink`, {}); if (r.note) alert(r.note); } catch (e) { alert(e.message); }
  refresh();
}

function renderSavedPanel() {
  const sv = state.saved || {};
  $("#saved-missing").hidden = !!sv.available;
  $("#saved-enable").disabled = !sv.available;
  $("#saved-off").hidden = !!sv.enabled;
  $("#saved-on").hidden = !sv.enabled;
  if (!sv.enabled) return;
  const f = [`Kept encrypted in ${sv.folder}`, `using ${size(sv.used_bytes || 0)}`];
  f.push(sv.secrets === "keychain" ? "key in the macOS Keychain" : "key in an evaluation file (test use only)");
  if (sv.code_set) f.push(`recovery code made ${when(sv.code_set)}`);
  if (sv.offmac) f.push(`also copied to ${sv.offmac}`);
  if (sv.last_check) f.push(sv.check_error ? `last check found a problem: ${sv.check_error}` : `last full check ${ago(sv.last_check)}`);
  $("#saved-facts").textContent = f.join(" · ");
  if (document.activeElement !== $("#saved-policy")) $("#saved-policy").value = sv.policy || "1y";
  $("#offmac-stop").hidden = !sv.offmac;
}

function showCode(code) {
  $("#code-value").textContent = code;
  $("#code-box").hidden = false;
  $("#code-done").focus();
}

let browsing = null;
async function openBrowse(id, name) {
  browsing = { id, name, files: [], version: null };
  $("#browse").hidden = false;
  $("#browse-h").textContent = `Recover from saved copies · ${name}`;
  $("#files").hidden = true;
  say($("#files-status"), "");
  const box = $("#versions");
  box.replaceChildren();
  say(box, "Reading saved copies …");
  $("#browse").scrollIntoView({ behavior: "smooth" });
  try {
    const r = await api(`/api/devices/${id}/saved`);
    box.replaceChildren();
    if (!r.versions.length) { say(box, "No saved copies for this phone yet."); return; }
    for (const v of r.versions) {
      const row = document.createElement("div");
      row.className = "row small version";
      const t = document.createElement("span");
      t.textContent = `${when(v.time)} · ${v.files} files · ${size(v.bytes)} · ${v.source === "offmac" ? "away from this Mac" : "on this Mac"}${v.partial ? " · partial" : ""}${v.unusual ? " · after an unusual change" : ""}`;
      const b = document.createElement("button");
      b.className = "soft";
      b.textContent = "Show files";
      b.onclick = () => showFiles(v);
      row.append(t, b);
      box.append(row);
    }
  } catch (e) { say(box, e.message, "error"); }
}

async function showFiles(v) {
  browsing.version = v;
  $("#files").hidden = false;
  say($("#files-status"), "");
  $("#files-head").textContent = "Reading …";
  try {
    const r = await api(`/api/devices/${browsing.id}/saved/${v.source}/${v.id}`);
    browsing.files = r.files;
    const gone = r.files.filter((f) => f.gone).length;
    $("#files-head").textContent = `Saved copy of ${when(r.taken)}: ${r.files.length} files${r.complete ? "" : `, partial (${r.pending} not saved)`}` +
      (gone ? ` · ${gone} of them were not on the phone at the newest copy (deleted or renamed)` : "");
    $("#browse-warn").textContent = `This is the phone as it was on ${when(r.taken)}, not what is on the phone now.`;
    drawFiles();
  } catch (e) { $("#files-head").textContent = e.message; }
}

const EXT = { photos: /\.(jpe?g|png|heic|heif|webp|gif|dng|raw)$/i, videos: /\.(mp4|mov|3gp|mkv|webm|avi|m4v)$/i,
  documents: /\.(pdf|docx?|xlsx?|pptx?|txt|odt|ods|rtf|csv|md|epub)$/i, audio: /\.(mp3|m4a|aac|wav|ogg|opus|flac|amr)$/i };
function drawFiles() {
  const flt = $("#files-filter").value;
  const tree = $("#files-tree");
  tree.replaceChildren();
  const shown = browsing.files.filter((f) => flt === "all" || (flt === "gone" ? f.gone : EXT[flt] && EXT[flt].test(f.path))).slice(0, 2000);
  for (const f of shown) {
    const l = document.createElement("label");
    const c = document.createElement("input");
    c.type = "checkbox"; c.value = `${f.scope}/${f.path}`; c.checked = $("#files-all").checked;
    const n = document.createElement("span");
    n.textContent = `${f.scope}/${f.path}${f.gone ? " · not on the phone now" : ""}${f.stale ? " · older version" : ""}`;
    const sz = document.createElement("span");
    sz.className = "size"; sz.textContent = size(f.size);
    l.append(c, n, sz);
    tree.append(l);
  }
  if (!shown.length) say(tree, "No files match.");
}

async function restoreSelected() {
  const keys = [...$("#files-tree").querySelectorAll("input:checked")].map((c) => c.value);
  if (!keys.length) { say($("#files-status"), "Choose at least one file.", "error"); return; }
  try {
    await api(`/api/devices/${browsing.id}/restore`, { source: browsing.version.source, snapshot: browsing.version.id, keys });
    say($("#files-status"), `Recovering ${keys.length} files. Progress is shown below.`);
  } catch (e) { say($("#files-status"), e.message, "error"); }
  refresh();
}

function jobText(j) {
  const t = j.totals;
  const parts = [];
  if (t.files) parts.push(`${t.done} of ${t.files - t.skipped} files · ${size(t.bytes_done)} of ${size(Math.max(0, t.bytes - t.bytes_skipped))}`);
  if (t.failed) parts.push(`${t.failed} failed`);
  if (t.skipped && j.kind === "backup") parts.push(`${t.skipped} unchanged`);
  if (j.mailbox_files) parts.push(`${j.mailbox_files} through the mailbox`);
  return parts.join(" · ");
}

async function renderJobs() {
  const box = $("#jobs");
  $("#no-jobs").hidden = state.jobs.length > 0;
  box.replaceChildren();
  for (const j of state.jobs) {
    const dev = state.devices.find((d) => d.id === j.device);
    const el = document.createElement("article");
    el.className = "job";
    const head = document.createElement("div");
    head.className = "job-head";
    const title = document.createElement("h3");
    title.textContent = `${KIND[j.kind] || FILTERS[j.filter] || j.filter} · ${dev ? dev.name : "Removed phone"}`;
    const pill = document.createElement("span");
    pill.className = `pill ${["stopped", "removed", "failed"].includes(j.phase) ? "removed" : ["paused", "waiting"].includes(j.phase) ? "paused" : ""}`;
    pill.textContent = PHASES[j.phase] || j.phase;
    head.append(title, pill);
    el.append(head);
    const t = j.totals;
    const total = t.files - t.skipped;
    if (total > 0) {
      const bar = document.createElement("progress");
      bar.max = total; bar.value = t.done + t.failed;
      bar.setAttribute("aria-label", "Files copied");
      el.append(bar);
    }
    const info = document.createElement("p");
    info.className = "reason";
    const hint = j.phase === "waiting" && j.kind === "manage" ? "Waiting for the phone's owner to allow changes. They see a notification on the phone; nothing changes unless they allow it."
      : j.phase === "waiting" ? (j.wakes ? "The phone was woken. If it does not answer, the request waits up to three days." : "The request waits up to three days. Keep this Mac awake and online.")
      : j.phase === "fallback" ? "Emergency mailbox: about 16 MB every 3 hours within ntfy.sh's free limits, for a few small files. Larger files wait for a direct connection or synchronisation." : "";
    info.textContent = [jobText(j), j.reason, hint].filter(Boolean).join(" · ");
    el.append(info);
    if (j.kind === "restore") {
      const n = document.createElement("p");
      n.className = "hint";
      n.textContent = `From the saved copy of ${when(j.saved_at)}${j.source === "offmac" ? ", kept away from this Mac" : ""}. These are not the phone's current files.`;
      el.append(n);
    }
    const synced = dev && dev.synced && dev.synced.linked && (dev.synced.folders || []).length > 0;
    if (j.kind === "recover" && synced && (j.phase === "waiting" || j.phase === "failed" || j.phase === "paused")) {
      const n = document.createElement("div");
      n.className = "row small";
      const t = document.createElement("span");
      const names = dev.synced.folders.map((f) => f.label).join(", ");
      t.textContent = `If a direct connection is not possible: ${names} ${dev.synced.folders.length > 1 ? "are" : "is"} synchronised to this Mac${dev.synced.last_sync ? ` (last complete ${ago(dev.synced.last_sync)})` : ""}, through a relay when needed.`;
      const b = document.createElement("button");
      b.className = "soft"; b.textContent = "Synchronise now";
      b.onclick = () => syncNow(dev.id, "recovery");
      n.append(t, b);
      el.append(n);
    }
    if (j.kind === "recover" && j.phase === "waiting" && dev && dev.saved && dev.saved.last && state.saved.enabled) {
      const n = document.createElement("div");
      n.className = "row small";
      const t = document.createElement("span");
      t.textContent = `The phone has not answered yet. A saved copy from ${when(dev.saved.last)} is available now.`;
      const b = document.createElement("button");
      b.className = "soft"; b.textContent = "Recover from the saved copy instead";
      b.onclick = () => openBrowse(dev.id, dev.name);
      n.append(t, b);
      el.append(n);
    }
    const dest = document.createElement("p");
    dest.className = "path";
    dest.textContent = j.dest;
    el.append(dest);
    const row = document.createElement("div");
    row.className = "row";
    const btn = (label, cls, fn) => { const b = document.createElement("button"); b.className = cls; b.textContent = label; b.onclick = fn; row.append(b); };
    const terminal = ["complete", "stopped", "removed", "cancelled", "failed"].includes(j.phase);
    if (j.filter === "live" && !terminal) btn("Open", "primary", () => showLive(j.id, j.device));
    if (j.running && !terminal && j.filter !== "live") btn("Pause", "soft", () => act(j.id, "pause"));
    if (!j.running && !terminal) btn("Resume", j.filter === "live" ? "soft" : "primary", () => act(j.id, "resume"));
    if (!terminal) btn("Cancel", "link", () => act(j.id, "cancel"));
    if (t.failed || (terminal && t.pending)) btn(j.kind === "restore" ? "Try these files from the phone" : "Retry failed files", "soft", () => act(j.id, "retry"));
    el.append(row);
    if (j.phase === "choosing") await chooser(el, j);
    box.append(el);
  }
}

async function chooser(el, j) {
  const detail = await api(`/api/jobs/${j.id}`);
  const tree = document.createElement("div");
  tree.className = "tree";
  for (const it of detail.items.filter((i) => i.state === "pending")) {
    const l = document.createElement("label");
    const c = document.createElement("input");
    c.type = "checkbox";
    c.value = JSON.stringify({ Scope: it.scope, Path: it.path });
    c.checked = open.has(c.value);
    c.onchange = () => (c.checked ? open.add(c.value) : open.delete(c.value));
    const n = document.createElement("span");
    n.textContent = `${it.scope}/${it.path}`;
    const s = document.createElement("span");
    s.className = "size";
    s.textContent = size(it.size);
    l.append(c, n, s);
    tree.append(l);
  }
  const go = document.createElement("button");
  go.className = "primary";
  go.textContent = "Recover selected";
  go.onclick = async () => {
    const items = [...tree.querySelectorAll("input:checked")].map((c) => JSON.parse(c.value));
    try { await api(`/api/jobs/${j.id}/select`, { items }); open.clear(); refresh(); } catch (e) { alert(e.message); }
  };
  el.append(tree, go);
}

async function act(id, a) {
  try { await api(`/api/jobs/${id}/${a}`, {}); } catch (e) { alert(e.message); }
  refresh();
}
async function newJob(device, filter, fallback) {
  try { await api("/api/jobs", { device, kind: "recover", filter, fallback: !!fallback }); } catch (e) { alert(e.message); }
  refresh();
}
async function forget(id, name) {
  if (!confirm(`Forget ${name}? This Mac will stop asking for files and tells the phone. Copies already saved stay on this Mac. Remove the computer on the phone too.`)) return;
  try { const r = await api(`/api/devices/${id}/forget`, {}); if (r.note) alert(r.note); } catch (e) { alert(e.message); }
  refresh();
}

function renderPair(p) {
  const st = $("#pair-status");
  if (!p || !p.stage) return;
  if (p.stage === "waiting") say(st, "Waiting for the phone. Keep Companion open on the pairing screen.");
  if (p.stage === "code") {
    st.replaceChildren();
    const h = document.createElement("p"); h.textContent = "Do these match? Visual check only: compare this code with the phone and never type it anywhere.";
    const c = document.createElement("p"); c.className = "code"; c.textContent = p.code;
    const n = document.createElement("p"); n.textContent = "Tap Trust Mac on the phone only if every digit matches.";
    st.append(h, c, n);
  }
  if (p.stage === "done") say(st, `${p.name} is paired. On the phone, turn on ongoing recovery to reach it from anywhere.`);
  if (p.stage === "failed") say(st, p.error, "error");
}

async function refresh() {
  try {
    state = await api("/api/state");
  } catch (e) {
    return;
  }
  $("#store-note").hidden = state.store !== "insecure-file";
  renderSavedPanel();
  renderDevices();
  renderPair(state.pairing);
  const focusInTree = document.activeElement && document.activeElement.closest(".tree");
  if (!focusInTree) await renderJobs();
  if (typeof liveTick === "function") liveTick();
}

$("#pair-open").onclick = () => { $("#pair").hidden = false; $("#invite").focus(); };
$("#invite").oninput = e => {
  const field = e.target, value = field.value.trim();
  if (/^[a-z0-9]{1,4}(-?[a-z0-9]{0,4})?$/i.test(value)) {
    field.value = value.toUpperCase().replace(/^(.{4})([A-Z0-9])/, "$1-$2");
  }
};
$("#pair-close").onclick = () => { $("#invite").value = ""; $("#pair").hidden = true; };
$("#pair-go").onclick = async () => {
  try { await api("/api/pair", { invite: $("#invite").value.trim(), name: $("#pname").value }); $("#invite").value = ""; }
  catch (e) { say($("#pair-status"), e.message, "error"); }
  refresh();
};
$("#saved-enable").onclick = async () => {
  try { const r = await api("/api/saved/enable", { policy: $("#saved-policy-new").value }); showCode(r.code); }
  catch (e) { say($("#saved-status"), e.message, "error"); }
  refresh();
};
$("#saved-policy").onchange = () => api("/api/saved/policy", { policy: $("#saved-policy").value }).catch((e) => alert(e.message));
$("#saved-code").onclick = async () => {
  if (!confirm("Make a new recovery code? The current code stops working.")) return;
  try { const r = await api("/api/saved/code", {}); showCode(r.code); } catch (e) { say($("#saved-status"), e.message, "error"); }
};
$("#offmac-go").onclick = async () => {
  say($("#saved-status"), "Preparing the location …");
  try { const r = await api("/api/saved/offmac", { repo: $("#offmac").value }); say($("#saved-status"), "Saved copies will also be kept there from the next copy on. Your recovery code has changed:"); showCode(r.code); $("#offmac").value = ""; }
  catch (e) { say($("#saved-status"), e.message, "error"); }
  refresh();
};
$("#offmac-stop").onclick = async () => {
  try { const r = await api("/api/saved/offmac/remove", {}); say($("#saved-status"), r.note); } catch (e) { alert(e.message); }
  refresh();
};
$("#saved-verify").onclick = async () => {
  try { await api("/api/saved/verify", {}); say($("#saved-status"), "Checking saved copies in the background. The result appears above when done."); } catch (e) { alert(e.message); }
};
$("#code-done").onclick = () => { $("#code-value").textContent = ""; $("#code-box").hidden = true; say($("#saved-status"), ""); };
$("#browse-close").onclick = () => { $("#browse").hidden = true; browsing = null; };
$("#files-filter").onchange = drawFiles;
$("#files-all").onchange = drawFiles;
$("#files-go").onclick = restoreSelected;
$("#code-go").onclick = async () => {
  try { await api("/api/stopcode", { code: $("#code").value }); say($("#code-status"), "Stop sent. The phone ends ongoing recovery at its next check, usually within 15 minutes when it is online."); $("#code").value = ""; }
  catch (e) { say($("#code-status"), e.message, "error"); }
};
refresh();
setInterval(refresh, 2000);
