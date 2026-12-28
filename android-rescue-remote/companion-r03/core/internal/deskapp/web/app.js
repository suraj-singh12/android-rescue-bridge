"use strict";
// R0.7 desktop evaluation app. Plain DOM, no external code. All text is
// inserted with textContent; phone-provided names are never parsed as HTML.
const $ = (s, el = document) => el.querySelector(s);
const STATES = {
  online: "Online", offline: "Offline", serving: "Reachable now", paused: "Paused on phone",
  restricted: "Needs attention", off: "Ongoing recovery off", removed: "Removed by phone", unknown: "Waiting for first check-in",
};
const PHASES = {
  waiting: "Waiting for the phone", connecting: "Connecting directly", listing: "Reading folder list",
  choosing: "Choose files", copying: "Copying and verifying", fallback: "Slow mailbox copy", complete: "Complete", stopped: "Stopped on the phone",
  removed: "Phone removed this computer", paused: "Paused", cancelled: "Cancelled", failed: "Could not continue",
};
const FILTERS = { photos: "Photos", videos: "Videos", documents: "Documents", audio: "Audio", all: "Everything", selected: "Selected files", browse: "Browse" };
let state = { devices: [], jobs: [] };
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
      $(".browse", card).onclick = () => newJob(d.id, "browse", $(".fb", card).checked);
      $(".forget", card).onclick = () => forget(d.id, d.name);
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
    $(".quick", card).disabled = $(".browse", card).disabled = !usable;
  }
  for (const card of [...box.children]) if (!state.devices.some((d) => d.id === card.dataset.id)) card.remove();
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
    title.textContent = `${j.kind === "backup" ? "Keep a copy" : FILTERS[j.filter] || j.filter} · ${dev ? dev.name : "Removed phone"}`;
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
    const hint = j.phase === "waiting" ? (j.wakes ? "The phone was woken. If it does not answer, the request waits up to three days." : "The request waits up to three days. Keep this Mac awake and online.")
      : j.phase === "fallback" ? "About 16 MB every 3 hours within ntfy.sh's free limits. Larger files wait for a direct connection." : "";
    info.textContent = [jobText(j), j.reason, hint].filter(Boolean).join(" · ");
    el.append(info);
    const dest = document.createElement("p");
    dest.className = "path";
    dest.textContent = j.dest;
    el.append(dest);
    const row = document.createElement("div");
    row.className = "row";
    const btn = (label, cls, fn) => { const b = document.createElement("button"); b.className = cls; b.textContent = label; b.onclick = fn; row.append(b); };
    const terminal = ["complete", "stopped", "removed", "cancelled", "failed"].includes(j.phase);
    if (j.running && !terminal) btn("Pause", "soft", () => act(j.id, "pause"));
    if (!j.running && !terminal) btn("Resume", "primary", () => act(j.id, "resume"));
    if (!terminal) btn("Cancel", "link", () => act(j.id, "cancel"));
    if (t.failed || (terminal && t.pending)) btn("Retry failed files", "soft", () => act(j.id, "retry"));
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
    const h = document.createElement("p"); h.textContent = "Compare this code with the phone:";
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
  renderDevices();
  renderPair(state.pairing);
  const focusInTree = document.activeElement && document.activeElement.closest(".tree");
  if (!focusInTree) await renderJobs();
}

$("#pair-open").onclick = () => { $("#pair").hidden = false; $("#invite").focus(); };
$("#pair-close").onclick = () => { $("#pair").hidden = true; };
$("#pair-go").onclick = async () => {
  try { await api("/api/pair", { invite: $("#invite").value.trim(), name: $("#pname").value }); $("#invite").value = ""; }
  catch (e) { say($("#pair-status"), e.message, "error"); }
  refresh();
};
$("#code-go").onclick = async () => {
  try { await api("/api/stopcode", { code: $("#code").value }); say($("#code-status"), "Stop sent. The phone ends ongoing recovery at its next check, usually within 15 minutes when it is online."); $("#code").value = ""; }
  catch (e) { say($("#code-status"), e.message, "error"); }
};
refresh();
setInterval(refresh, 2000);
