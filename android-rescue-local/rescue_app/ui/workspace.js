"use strict";

const ICONS = {
  rescue: '<path d="M12 3 20 6v5c0 4.8-3.2 8-8 10-4.8-2-8-5.2-8-10V6z"/><path d="M12 8v7m-3-3 3 3 3-3"/>',
  folder: '<path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  history: '<path d="M3 12a9 9 0 1 1 2.8 6.5M3 6v6h6m3-5v5l3 2"/>',
  terminal: '<rect x="3" y="4.5" width="18" height="15" rx="3"/><path d="m7 9 3 3-3 3m6 0h4"/>',
  tools: '<path d="M4 7h16M4 12h16M4 17h16"/><circle cx="8" cy="7" r="2"/><circle cx="15" cy="12" r="2"/><circle cx="10" cy="17" r="2"/>',
  phone: '<rect x="7" y="2.5" width="10" height="19" rx="2.5"/><path d="M11 18.5h2"/>',
  usb: '<path d="M12 21V4m-2.5 2.5L12 4l2.5 2.5M12 17l-5-4V9m5 5 5-4V7"/><circle cx="7" cy="8" r="1"/><path d="M16 5h2v2h-2z"/>',
  wifi: '<path d="M3 9a15 15 0 0 1 18 0M6 13a10 10 0 0 1 12 0m-9 4a5 5 0 0 1 6 0"/><circle cx="12" cy="20" r=".5"/>',
  arrow: '<path d="M4 12h15m-6-6 6 6-6 6"/>',
  chevron: '<path d="m9 6 6 6-6 6"/>',
  down: '<path d="m6 9 6 6 6-6"/>',
  back: '<path d="M20 12H5m6-6-6 6 6 6"/>',
  up: '<path d="M12 20V5m-6 6 6-6 6 6"/>',
  help: '<circle cx="12" cy="12" r="9"/><path d="M9.5 9a2.5 2.5 0 1 1 4 2c-1.1.8-1.5 1.2-1.5 2.5m0 3h.01"/>',
  check: '<path d="m5 12 4 4 10-10"/>',
  close: '<path d="m6 6 12 12M18 6 6 18"/>',
  file: '<path d="M6 3h8l4 4v14H6zM14 3v5h4m-9 5h6m-6 4h6"/>',
  image: '<rect x="3" y="4" width="18" height="16" rx="3"/><circle cx="9" cy="9" r="1.5"/><path d="m4 17 5-4 3 3 4-5 5 5"/>',
  music: '<path d="M9 18V5l11-2v13M9 9l11-2"/><ellipse cx="6" cy="18" rx="3" ry="2"/><ellipse cx="17" cy="16" rx="3" ry="2"/>',
  download: '<path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4"/>',
  search: '<circle cx="10.5" cy="10.5" r="5.5"/><path d="m15 15 4.5 4.5"/>',
  mac: '<rect x="4" y="4" width="16" height="12" rx="2"/><path d="M2 20h20"/>',
  alert: '<path d="M12 3 2.5 20h19zM12 9v4m0 3.5h.01"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  expand: '<path d="M14 4h6v6m0-6-6 6M10 20H4v-6m0 6 6-6"/>',
  collapse: '<path d="M20 4l-6 6m0-6v6h6M4 20l6-6m0 6v-6H4"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-8h.01"/>',
  share: '<path d="M12 15V3m-4 4 4-4 4 4M8.5 10H6.5a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-7a2 2 0 0 0-2-2h-2"/>',
  layers: '<path d="m12 3 9 5-9 5-9-5zm-9 9 9 5 9-5M3 16l9 5 9-5"/>'
};

const $ = id => document.getElementById(id);
const escape = value => String(value ?? "").replace(/[&<>"']/g, char => ({
  "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"
})[char]);
const icon = name => `<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name]}</svg>`;
const button = (label, act, options = {}) => {
  const { style = "secondary", glyph, tail, value, key = act, disabled = false, attrs = "" } = options;
  return `<button type="button" class="button ${style}" data-act="${act}" data-key="${escape(key)}"${value === undefined ? "" : ` data-value="${escape(value)}"`}${disabled ? " disabled" : ""} ${attrs}>${glyph ? icon(glyph) : ""}<span>${escape(label)}</span>${tail ? icon(tail) : ""}</button>`;
};
const iconButton = (label, act, glyph, options = {}) => button(label, act, {
  ...options, glyph, style: "icon-button", attrs: `aria-label="${escape(label)}" title="${escape(label)}" ${options.attrs || ""}`
});

const labels = { rescue: "Rescue", browse: "Files", share: "Share", history: "Transfers" };
const current = new Map();
let connection = {}, selectedDevice = null, selectedIdentity = "", mode = "basic", route = "rescue", step = "connect";
let drawer = false, dockHeight = innerHeight <= 830 ? 250 : 276;
let modal, modalReturn, messageTimer, ticking = false;
let selectedJob = "", transfers = [], jobDetail = null;
const ready = () => connection.state === "connected" && Boolean(selectedDevice);
const generation = () => connection.connection_generation;
const power = () => mode === "power";
const terminalVisible = () => power() || drawer;
const basename = path => path.split("/").filter(Boolean).at(-1) || path;
const parent = path => path.slice(0, path.lastIndexOf("/")) || "/";
const within = (path, base) => path === base || path.startsWith(base + "/");
const number = new Intl.NumberFormat("en", { maximumFractionDigits: 1 });
const size = bytes => bytes == null ? "—" : bytes >= 1e9 ? number.format(bytes / 1e9) + " GB" :
  bytes >= 1e6 ? number.format(bytes / 1e6) + " MB" : bytes >= 1000 ? number.format(bytes / 1000) + " KB" : bytes + " B";
const countText = count => `${count} ${count === 1 ? "file" : "files"}`;
const glyphForRoute = { rescue: "rescue", browse: "folder", share: "share", history: "history" };

async function api(path, data, text = false) {
  const options = { cache: "no-store", headers: { "X-Rescue-Token": TOKEN } };
  if (data !== undefined) {
    options.method = "POST";
    options.headers["Content-Type"] = "application/json";
    options.body = JSON.stringify(data);
  }
  const response = await fetch(path, options);
  if (!response.ok) {
    const body = await response.json().catch(() => ({}));
    const error = new Error(body.error || body.detail || "This action couldn’t finish.");
    error.status = response.status;
    throw error;
  }
  return text ? response.text() : response.json();
}

function announce(message) {
  clearTimeout(messageTimer);
  $("message").textContent = message;
  $("message").hidden = !message;
  if (message) messageTimer = setTimeout(() => { $("message").hidden = true; }, 6000);
}

function focusKey(key) {
  if (!key) return false;
  const target = document.querySelector(`[data-key="${CSS.escape(key)}"]`);
  if (!target || !target.getClientRects().length || target.disabled) return false;
  target.focus({ preventScroll: true });
  return document.activeElement === target;
}

function replace(id, html) {
  if (current.get(id) === html) return;
  const node = $(id);
  const focused = document.activeElement;
  const key = node.contains(focused) ? focused.dataset.key : null;
  const cursor = key && typeof focused.selectionStart === "number" ?
    [focused.selectionStart, focused.selectionEnd] : null;
  const scroll = node.querySelector("[data-rescue-scroll]");
  const scrollTop = scroll?.scrollTop;
  const details = [...node.querySelectorAll("details[data-keep-open]")].map(item => [item.dataset.keepOpen, item.open]);
  node.innerHTML = html;
  const nextScroll = node.querySelector("[data-rescue-scroll]");
  if (scroll && nextScroll?.dataset.rescueScroll === scroll.dataset.rescueScroll) nextScroll.scrollTop = scrollTop;
  for (const [name, open] of details) {
    const item = node.querySelector(`details[data-keep-open="${CSS.escape(name)}"]`);
    if (item) item.open = open;
  }
  current.set(id, html);
  if (key && focusKey(key) && cursor) document.activeElement.setSelectionRange(...cursor);
  else if (key && document.activeElement === document.body && node.getClientRects().length) {
    (node.querySelector("h1, h2[tabindex], button:not([disabled])") || node).focus({ preventScroll: true });
  }
}

const notice = (title, body, style = "") => `<div class="notice ${style}">${icon(style === "warning" ? "alert" : "info")}<div><strong>${escape(title)}</strong><p>${escape(body)}</p></div></div>`;
const pill = (label, tone = "") => `<span class="state-pill ${tone}"><i></i>${escape(label)}</span>`;
const entryIcon = (name, style = "") => `<span class="entry-icon ${style}">${icon(name)}</span>`;
const actions = (...items) => `<div class="actions">${items.join("")}</div>`;

function selectionActions(reviewAction, disabled, secondary, toggle = "") {
  return `<div class="actions selection-actions">${secondary}${actions(toggle,
    button("Review selection", reviewAction, { style: "primary", tail: "arrow", disabled }))}</div>`;
}

function selectAllControl(id, label, selected, total, busy = false) {
  const all = total > 0 && selected === total;
  const mixed = selected > 0 && !all;
  return `<label class="select-all-control" title="${label}">
    <input type="checkbox" id="${id}" data-key="${id}" aria-label="${label}"
      ${all ? " checked" : ""}${mixed ? ' data-mixed="true" aria-checked="mixed"' : ""}
      ${!total ? " disabled" : ""}${busy ? ' aria-disabled="true"' : ""}>
    <span class="select-all-track" aria-hidden="true"></span><span>Select All</span>
  </label>`;
}

function listFilters(prefix, query, sort) {
  return `<div class="catalog-filters">
    <label class="filter-box">${icon("search")}<input id="${prefix}-filter" data-key="${prefix}-filter" aria-label="Filter this list"
      value="${escape(query)}" type="search" placeholder="Filter this list…" maxlength="255" autocomplete="off"></label>
    <label class="catalog-sort"><span>Sort</span><select id="${prefix}-sort" data-key="${prefix}-sort">
      <option value="name">Name</option><option value="size"${sort === "size" ? " selected" : ""}>Size</option>
    </select></label>
  </div>`;
}

function intro(title, description, glyph) {
  return `<div class="page-intro">${glyph ? `<div class="feature-icon">${icon(glyph)}</div>` : ""}
    <h1 tabindex="-1">${escape(title)}</h1>${description ? `<p>${escape(description)}</p>` : ""}</div>`;
}

function steps(index) {
  return `<ol class="steps" aria-label="Rescue progress">${["Connect", "Choose", "Discover", "Review", "Copy", "Verify"].map((name, i) =>
    `<li class="${i === index ? "step-current" : i < index ? "step-done" : ""}"${i === index ? ' aria-current="step"' : ""}>
      <span class="step-number">${i < index ? icon("check") : i + 1}</span><span>${name}</span></li>`).join("")}</ol>`;
}

function render() {
  document.body.classList.toggle("power-mode", power());
  $("skip-workspace").href = power() ? "#terminal-toolbar" : "#content";
  $("navigation").hidden = $("content").hidden = $("active-copy").hidden = power();
  $("workbench").classList.toggle("dock-open", !power() && drawer);
  renderConnectionBadge();
  replace("utilities", `<div class="basic-utilities">${button("Terminal", "terminal-toggle", {
    glyph: "terminal", style: "utility", attrs: `aria-expanded="${drawer}" aria-controls="terminal"`
  })}</div><div class="mode-switch" role="group" aria-label="Workspace mode">${["basic", "power"].map(name =>
    button(name === "basic" ? "Basic" : "Power", "mode", { value: name, key: "mode-" + name, style: "mode-button",
      attrs: `aria-pressed="${mode === name}"` })).join("")}</div>`);
  if (!power()) {
    replace("navigation", Object.entries(labels).map(([name, title]) => button(title, "navigate", {
      value: name, key: "nav-" + name, glyph: glyphForRoute[name], style: "nav-button" + (route === name ? " current" : ""),
      attrs: route === name ? 'aria-current="page"' : ""
    })).join("") + button("Tools", "tools", { glyph: "tools", style: "text tools-button" }));
    replace("active-copy", activeStrip());
    renderContent();
  }
  paintScan();
  renderTerminal();
}

function renderConnectionBadge() {
  const transport = selectedDevice?.connection_kind === "wireless" ? "Wi-Fi" : "USB";
  const active = power() && transfers.find(job => liveTransfer.has(job.state));
  const status = (ready() ? transport + " connected" : connectionStatus()) +
    (active ? ` · ${active.unique_saved}/${totalFiles(active)} saved` : "");
  replace("connection-status", `<span class="connection-dot ${ready() ? "online" : ""}"></span>
    <span class="connection-label" title="${escape(status)}">${escape(selectedDevice ? model(selectedDevice) + " · " : "")}${escape(status)}</span>`);
}

function renderContent() {
  if (power()) return;
  replace("content", route === "browse" ? filesView() : route === "history" ? historyView() : route === "share" ? shareView() :
      step === "review" ? reviewView() : step === "choose" && ready() ? categoriesView() :
      step === "catalog" ? catalogView() : step === "job" ? jobView(shownJob()) : connectionView());
  for (const control of $("content").querySelectorAll("[data-mixed]")) control.indeterminate = true;
}

const model = row => row?.identity?.["ro.product.model"] || row?.model?.replaceAll("_", " ") || row?.serial || "Android phone";
const identityKey = identity => JSON.stringify(["ro.serialno", "ro.build.fingerprint", "ro.product.model"].map(key => identity?.[key] || ""));
function connectionStatus() {
  return ({
    authorization_required: "Approval required", connecting: "Checking identity…", detecting: "Checking connection…",
    reconnecting: "Disconnected", disconnected: "Disconnected", device_mismatch: "Different phone refused",
    identity_unverified: "Verification failed", unresponsive: "Phone not responding", ambiguous: "Choose a phone in Basic",
    pairing_required: "Wi-Fi setup", connection_failed: "Connection failed",
  })[connection.state] || "No phone";
}

function connectionView() {
  const state = connection.state;
  const rows = connection.devices || [];
  const usable = rows.filter(row => row.adb_state === "device");
  let title = "Connect your Android phone", description = "Connect your phone using a USB data cable and unlock it.";
  let status = "Waiting for your phone", tone = "", art = "", controls = [
    button("Connect over Wi-Fi instead", "wifi", { glyph: "wifi" }),
  ];
  if (ready()) {
    title = "Your phone is ready";
    description = "Choose what to bring over. Start with familiar categories or pick the exact files you need.";
    status = [model(selectedDevice), selectedDevice.serial, selectedDevice.connection_kind === "wireless" ? "Wi-Fi" : "USB"].join(" · ");
    tone = "green"; art = "ready";
    controls = [button("Quick Rescue", "quick", { style: "primary", tail: "arrow" }),
      button("Browse files", "navigate", { glyph: "folder", value: "browse" }), button("Send to phone", "send", { glyph: "share" })];
    if (usable.length > 1) controls.push(button(usable.some(row => row.related && row.serial !== selectedDevice.serial) ? "Choose a transport" : "Choose another phone", "devices", { style: "text" }));
  } else if (state === "authorization_required") {
    title = "Approve connection on your phone";
    description = "Unlock your phone. When Android asks to allow USB debugging, tap Allow.";
    status = "Waiting for approval"; tone = "amber"; art = "pending";
    controls = [button("USB debugging help", "connection-help", { glyph: "help" })];
  } else if (state === "device_mismatch" || (state === "reconnecting" && usable.length)) {
    title = "This is a different phone";
    description = "Reconnect the original phone to continue its rescue, or choose a phone for separate work.";
    status = "Wrong phone · resume blocked"; tone = "amber"; art = "wrong";
    controls = [button("Connection help", "connection-help", { glyph: "help" }),
      button("Choose a phone", "devices", { disabled: !usable.length })];
  } else if (["reconnecting", "disconnected", "unresponsive", "identity_unverified", "connection_failed"].includes(state)) {
    title = ["identity_unverified", "connection_failed"].includes(state) ? "Couldn’t verify your phone" : "Your phone disconnected";
    description = "Reconnect the same phone and keep it unlocked while we check its identity.";
    status = connectionStatus(); tone = "amber"; art = "disconnected";
    controls = [button("Check again", "refresh-connection", { style: "secondary" }), button("Connect over Wi-Fi", "wifi", { glyph: "wifi" })];
  } else if (state === "connecting" || state === "detecting") {
    title = "Checking your phone…"; description = "Checking the connection and identity of your phone."; status = "Verifying phone"; controls = [];
  } else if (usable.length) {
    title = usable.length > 1 ? "Choose your Android phone" : "Connect your Android phone";
    description = usable.length > 1 ? "Choose the phone you want to rescue." : "Choose your phone to verify the connection.";
    status = "Select a phone to continue";
    controls = [deviceOptions(usable), ...controls];
  }
  return `<div class="page rescue-page">${steps(ready() ? 1 : 0)}
    <section class="connect-card"><div class="connect-copy"><div class="feature-icon">${icon("phone")}</div>
      <h1 tabindex="-1">${title}</h1><p>${description}</p><div class="connect-state">${pill(status, tone)}</div>${actions(...controls)}</div>
      <div class="phone-art${art === "disconnected" ? " cable-out" : ""}" aria-hidden="true">
        <div class="art-grid"></div><div class="art-orbit orbit-large"></div><div class="art-orbit orbit-small"></div>
        <div class="art-phone"><div class="art-camera"></div><div class="art-symbol">${icon(ready() ? "check" : "usb")}</div><div class="art-home"></div></div>
        <div class="art-plug"></div><div class="art-wire"></div><div class="art-caption"><i></i>${({ready:"Phone verified",pending:"Approval on phone",disconnected:"Cable disconnected",wrong:"Check phone identity"})[art] || "USB data connection"}</div>
      </div></section>
    <div class="connection-help"><span class="help-icon">${icon(ready() ? "rescue" : "help")}</span><div><strong>${ready() ? "Your phone stays in your hands" : "Can’t see your phone?"}</strong>
    <p>${ready() ? "Only choose files you’re authorized to access." : "Check the cable, keep the phone unlocked and look for a prompt on Android."}</p></div>
      ${ready() ? "" : button("Connection help", "connection-help", { style: "text", tail: "chevron", key: "connection-footer" })}</div>
  </div>`;
}

function deviceOptions(rows) {
  const related = rows.filter(row => row.related);
  const other = related.length > 1 ? rows.filter(row => !row.related) : rows;
  const draw = (row, samePhone = false) => {
    const kind = row.connection_kind === "wireless" ? "Wi-Fi" : "USB";
    const current = ready() && row.serial === selectedDevice.serial;
    return button((samePhone ? kind : model(row)) + " · " + row.serial + (current ? " · Current" : ""), "connect", {
      glyph: samePhone ? (kind === "Wi-Fi" ? "wifi" : "usb") : "phone",
      value: row.serial, key: "device-" + row.serial, disabled: current,
    });
  };
  return `<div class="device-options">${related.length > 1 ?
    `<div class="phone-transports"><strong>${escape(model(selectedDevice) + " · Same verified phone")}</strong>
      <div class="device-options">${related.map(row => draw(row, true)).join("")}</div></div>` : ""}
    ${other.map(row => draw(row)).join("")}</div>`;
}

function navigate(next, nextStep = "connect") {
  route = next;
  step = nextStep;
  render();
  $("content").scrollTop = 0;
  if (next === "browse") ensureFolder();
  $("content").querySelector("h1")?.focus({ preventScroll: true });
}

function switchMode(value) {
  if (value === mode) return;
  if (!power()) basicScroll = $("content").scrollTop;
  mode = value;
  render();
  if (!power()) $("content").scrollTop = basicScroll;
  focusKey("mode-" + mode);
}
let basicScroll = 0;

function formField(label, name, value = "", placeholder = "", type = "text") {
  return `<label class="form-field"><span>${escape(label)}</span><input name="${name}" type="${type}" data-key="form-${name}"
    value="${escape(value)}" placeholder="${escape(placeholder)}" autocomplete="off" autocapitalize="off" spellcheck="false" required></label>`;
}
const submit = label => `<button type="submit" class="button primary" data-key="dialog-submit">${escape(label)}</button>`;
const form = (name, fields, label) => `<form data-form="${name}">${fields}<p class="form-error" id="form-error" role="alert" hidden></p>
  <div class="dialog-actions">${button("Cancel", "close-dialog", { style: "text", key: "cancel-dialog" })}${submit(label)}</div></form>`;

function showModal(title, description, body, kind = "", wide = false, footer = "", back = "") {
  const dlg = $("dialog");
  if (!dlg.open) modalReturn = document.activeElement;
  modal = kind;
  dlg.dataset.kind = kind;
  dlg.className = wide ? "wide-dialog" : "";
  dlg.innerHTML = `<div class="dialog-header"><div>${back}<h2 id="dialog-title" tabindex="-1">${escape(title)}</h2>
    ${description ? `<p>${escape(description)}</p>` : ""}</div>${iconButton("Close dialog", "close-dialog", "close")}</div><div class="dialog-body">${body}</div>${footer ? `<footer class="dialog-footer">${footer}</footer>` : ""}`;
  if (!dlg.open) dlg.showModal();
  (dlg.querySelector("input:not([type=checkbox]):not([type=hidden])") || $("dialog-title")).focus();
}

function dismissModal(restore = true) {
  panelTrail.length = 0;
  modal = null;
  $("dialog").close();
  if (!restore) return;
  if (modalReturn?.isConnected && modalReturn.getClientRects().length) modalReturn.focus();
  else if (!focusKey(modalReturn?.dataset.key)) $("content").querySelector("h1")?.focus();
}

function fail(error) {
  const target = $("dialog").open && $("form-error");
  if (target) { target.hidden = false; target.textContent = error.message; }
  else announce(error.message);
}

let stateSignature = "";
async function tick() {
  if (ticking) return ticking;
  ticking = (async () => {
    const next = await api("/api/state?compact=1");
    const previous = generation();
    connection = next;
    selectedDevice = next.devices.find(row => row.serial === next.selected_serial && row.identity?.["ro.serialno"]);
    if (generation() !== previous) {
      if (catalogDraft && catalogDraft.generation !== generation()) {
        retireCatalog();
        if (step === "catalog") step = "connect";
        announce("Phone connection changed. Discover matching files again to make a new selection.");
      }
      const key = ready() ? identityKey(selectedDevice.identity) : "";
      if (key && selectedIdentity !== key && step !== "job") step = "connect";
      if (key) selectedIdentity = key;
      if ((review || scanning) && (review || scanning).generation !== generation()) {
        cancelReview();
        if (step === "review") step = "connect";
        announce("Phone connection changed. Review the current selection again.");
      }
      if (draft().search?.generation !== generation()) draft().search = null;
      shareConnectionChanged();
    }
    updatePhoneTabs([]);
    const signature = JSON.stringify([next.state, next.detail, next.devices, next.selected_serial,
      next.settings, next.connection_generation]);
    if (signature !== stateSignature) {
      stateSignature = signature;
      render();
    } else if (step === "job" && route === "rescue" || route === "share") renderContent();
    if (route === "browse" && ready()) ensureFolder();
  })().catch(error => announce(error.message)).finally(() => { ticking = false; });
  return ticking;
}

let transferPolling = false, transferSignature = "";
async function pollTransfers() {
  if (transferPolling) return;
  transferPolling = true;
  try {
    const [{ transfers: rows }, { operations }] = await Promise.all([api("/api/transfers?compact=1"), api("/api/operations")]);
    const outbound = operations.filter(op => outboundKinds.has(op.kind));
    const signature = JSON.stringify([rows, outbound]);
    if ([...tabs.values()].some(tab => tab.outbound)) updateOutboundTabs().catch(fail);
    if (transferSignature === signature) return;
    transferSignature = signature;
    transfers = rows;
    sends = outbound;
    adoptShareJob();
    requestAnimationFrame(() => {
      if (!power()) replace("active-copy", activeStrip());
      if (route === "history" || route === "share" || (route === "rescue" && step === "job")) renderContent();
      if (power()) renderConnectionBadge();
    });
    updateJobDetails().then(renderContent).catch(fail);
    updateMacResults().then(renderTerminal).catch(fail);
  } catch (error) {
    announce(error.message);
  } finally { transferPolling = false; }
}

document.addEventListener("click", async event => {
  const control = event.target.closest("[data-act]");
  if (!control || control.disabled) return;
  try {
    const action = actionFor(control.dataset.act);
    if (action) await action(control.dataset.value, control, event);
  } catch (error) { fail(error); }
});
document.addEventListener("submit", async event => {
  const name = event.target.dataset.form;
  if (!name) return;
  event.preventDefault();
  const handler = formActions[name];
  if (!handler) return;
  const values = Object.fromEntries(new FormData(event.target));
  const send = event.submitter;
  if (send) send.disabled = true;
  try { await handler(values); }
  catch (error) { fail(error); }
  finally { if (send?.isConnected) send.disabled = false; }
});
$("dialog").addEventListener("cancel", event => { event.preventDefault(); dismissModal(); });

const workspaceActions = {
  navigate: value => navigate(value),
  mode: switchMode,
  quick: () => navigate("rescue", "choose"),
  "connect-view": () => navigate("rescue"),
  "close-dialog": () => dismissModal(),
  "connection-help": () => panel("Connection help", "Check Android authorization and the selected transport.", "connection-help",
    notice("USB debugging", "Use a USB data cable, unlock the phone and tap Allow when Android asks. Check Developer options if the prompt is missing.") +
    notice("Wireless debugging", "Keep both devices on the same local network. Pair once using Android’s pairing dialog, then use the separate connection port.") +
    notice("If Wi-Fi discovery is unavailable", "Enter the connection endpoint manually. On macOS, check Privacy & Security → Local Network if ADB reports a permission issue or the app cannot discover other local devices.") +
    actions(button("Check connection", "refresh-connection"), button("Wi-Fi setup", "wifi", { glyph: "wifi" }),
      button("Diagnostics", "diagnostics")) + '<p id="connection-help-state" role="status" class="dialog-note"></p>'),
  devices: async () => {
    await api("/api/scan_devices", {});
    await tick();
    showModal("Choose your Android transport", "The selected transport is verified before use. Switching ends work bound to the previous connection.",
      deviceOptions(connection.devices.filter(row => row.adb_state === "device")));
  },
  connect: async serial => { await api("/api/connect", { serial }); dismissModal(); await tick(); },
  "refresh-connection": async () => {
    await api("/api/scan_devices", {});
    await tick();
    if ($("connection-help-state")) $("connection-help-state").textContent = connection.detail;
  },
  wifi: () => panel("Connect over Wi-Fi", "Open Wireless debugging on your phone while both devices are on the same local network.", "wireless-pair",
    notice("Pair this Mac the first time", "Choose Pair device with pairing code on Android. Enter the address, temporary pairing port and six-digit code from that dialog.") +
    form("wifi-pair", formField("Pairing address and port", "endpoint", "", "192.168.1.10:37123") +
      '<label class="form-field"><span>Pairing code</span><input name="code" type="password" inputmode="numeric" pattern="[0-9]{6}" maxlength="6" autocomplete="off" required></label>', "Pair this Mac"),
    actions(button("Already paired", "wifi-connect", { style: "text", tail: "chevron" }))),
  "wifi-connect": () => wifiConnect(),
  "wireless-discovery": async () => {
    const results = $("wireless-discovery-results");
    results.textContent = "Looking for paired Wi-Fi transports…";
    try {
      const data = await api("/api/wireless/discovery");
      if (!results.isConnected) return;
      results.innerHTML = data.endpoints.length ? data.endpoints.map(value =>
        button(value, "use-wireless-endpoint", { value, key: "endpoint-" + value })).join("") :
        `<p>${escape(data.detail)}</p>`;
    } catch (error) { if (results.isConnected) results.textContent = error.message; }
  },
  "use-wireless-endpoint": address => {
    const field = $("dialog").querySelector('[name="endpoint"]');
    if (field) { field.value = address; field.focus(); }
  },
};
function wifiConnect(paired = false) {
  panel("Connect your paired phone", "Enter the address and connection port on the main Wireless debugging screen.", "wireless-connect",
    (paired ? notice("Paired with Android", "Connect below to verify the transport before starting work.") : "") +
    form("wifi-connect", formField("Connection address and port", "endpoint", "", "192.168.1.10:39411"), "Connect and verify") +
    actions(button("Find paired transports", "wireless-discovery", { style: "text", glyph: "wifi" })) +
    '<div id="wireless-discovery-results" class="actions dialog-note" aria-live="polite"></div>');
}

const connectionForms = {
  "wifi-pair": async values => { await api("/api/pair", values); if (modal === "wireless-pair") wifiConnect(true); },
  "wifi-connect": async ({ endpoint }) => { await api("/api/connect", { endpoint }); dismissModal(); await tick(); },
};
