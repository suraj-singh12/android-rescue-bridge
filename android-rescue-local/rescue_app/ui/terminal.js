const tabs = new Map();
const shellState = { starting: "Starting…", ready: "Ready", failed: "Couldn’t start", disconnected: "Disconnected", closed: "Closed" };
let selectedTab = "", displayedTab = "", termOpened = false, shellCounter = 0, macCounter = 0;
let resizeKey = "", sizeTimer;
const activeTab = () => tabs.get(selectedTab);
const tabReady = tab => Boolean(tab && ready() && tab.state === "ready" && tab.generation === generation());
const activeMacTab = () => [...tabs.values()].find(tab => tab.kind === "mac" && tabReady(tab) && !tab.activeJob);

function addTab(id, kind, values) {
  const tab = {
    id, kind, state: "starting", label: kind === "mac" ? "Mac ADB " + ++macCounter : "Phone Shell " + ++shellCounter,
    draft: "", scrollback: "", history: [], localHistory: [], historyIndex: null, direct: false,
    scrollBottom: true, scrollTop: 0, channels: { tail: Promise.resolve(), pending: 0, closed: false },
    ...values,
  };
  tabs.set(tab.id, tab);
  return tab;
}

function updatePhoneTabs(rows) {
  for (const row of rows) {
    let tab = tabs.get(row.id);
    if (!tab) tab = addTab(row.id, "phone", {
      device: model(connection.devices.find(device => device.serial === row.serial) || { serial: row.serial }),
      serial: row.serial, generation: row.connection_generation,
    });
    if (ready() && row.connection_generation === generation() && row.serial === selectedDevice.serial) {
      tab.identity = identityKey(selectedDevice.identity);
    }
    tab.state = row.state; tab.scrollback = row.scrollback || ""; tab.history = row.command_history || [];
    tab.error = row.error;

  }
  for (const tab of tabs.values()) {
    if (tab.kind === "mac" && tab.state === "ready" && (!ready() || tab.generation !== generation())) {
      tab.state = "disconnected";
      appendMac(tab, "[Disconnected · scrollback retained]");
    }
    if (!tabReady(tab) && (tab.state !== "starting" || tab.generation !== generation())) {
      tab.draft = ""; tab.direct = false; tab.channels.closed = true;
    }
  }
  if (!selectedTab && rows.length) selectedTab = rows[0].id;
}

function initTerminal() {
  $("terminal").innerHTML = `<div class="dock-resize" id="dock-resize" role="separator" aria-label="Terminal dock height" aria-orientation="horizontal"
      aria-valuemin="224" tabindex="0" data-key="dock-size"><span></span></div>
    <div class="terminal-tabs-line" id="terminal-toolbar" tabindex="-1">
      <div role="tablist" aria-label="Shell sessions" class="terminal-tabs" id="term-tabs"></div>
      <div class="terminal-actions" id="terminal-actions"></div></div>
    <div class="shell-area" id="shell-panel" role="tabpanel">
      <div class="shell-context"><span id="shell-context"></span><span class="shell-state" id="shell-state"></span></div>
      <div class="shell-screen" id="terminal-output" aria-label="Terminal scrollback and direct input" tabindex="0" data-key="terminal-output">
        <pre id="terminal-transcript"></pre><p id="shell-status" class="shell-status" hidden></p>
        <form class="prompt" id="shell-prompt" data-form="terminal-command" hidden>
          <label for="direct-command" aria-hidden="true" id="prompt-label"></label>
          <input id="direct-command" name="command" type="text" data-key="direct-command" aria-describedby="terminal-help"
            autocomplete="off" autocapitalize="off" spellcheck="false"></form></div>
      <div class="terminal-footer" id="terminal-hint"><span id="terminal-help"></span>
        <span class="key-hint">↑↓ history · Ctrl+C interrupt · Esc to tabs</span></div></div>`;
  new ResizeObserver(requestResize).observe($("terminal-output"));
  const separator = $("dock-resize");
  separator.addEventListener("pointerdown", event => {
    if (event.button !== 0) return;
    const startY = event.clientY, height = dockHeight;
    separator.setPointerCapture(event.pointerId);
    const move = e => resizeDock(height + startY - e.clientY);
    const stop = () => separator.removeEventListener("pointermove", move);
    separator.addEventListener("pointermove", move);
    separator.addEventListener("lostpointercapture", stop, { once: true });
    event.preventDefault();
    separator.focus();
  });
  separator.addEventListener("keydown", event => {
    const change = ({ ArrowUp: 24, ArrowDown: -24, Home: 224 - dockHeight, End: dockMax() - dockHeight })[event.key];
    if (change === undefined) return;
    event.preventDefault();
    resizeDock(dockHeight + change);
  });
  $("terminal-output").addEventListener("scroll", () => {
    const tab = activeTab();
    if (!tab) return;
    const pane = $("terminal-output");
    tab.scrollBottom = pane.scrollHeight - pane.scrollTop - pane.clientHeight < 25;
    tab.scrollTop = pane.scrollTop;
  });
  $("direct-command").addEventListener("input", event => {
    const tab = activeTab();
    if (!tabReady(tab)) return;
    if (tab.direct && tab.kind === "phone") {
      queuePhone(tab, event.target.value);
      event.target.value = "";
    } else tab.draft = event.target.value;
  });
  $("terminal-output").addEventListener("keydown", terminalKey);
  $("terminal-output").addEventListener("paste", event => {
    const tab = activeTab();
    if (!tabReady(tab) || tab.kind !== "phone" || event.target === $("direct-command") && !tab.direct) return;
    event.preventDefault();
    queuePhone(tab, event.clipboardData.getData("text"));
  });
}

const dockMax = () => Math.max(224, Math.min(530, Math.round(innerHeight * .65)));
function resizeDock(height) {
  dockHeight = Math.min(Math.max(height, 224), dockMax());
  $("terminal").style.setProperty("--dock-height", dockHeight + "px");
  $("dock-resize").setAttribute("aria-valuenow", dockHeight);
  $("dock-resize").setAttribute("aria-valuemax", dockMax());
  requestResize();
}
function setText(node, text) {
  if (node.textContent !== text) node.textContent = text;
}
function retiredShellHint(tab) {
  if (ready()) {
    if (!tab.identity) return "Phone connected. Confirm it’s the original phone before opening a new shell.";
    return tab.identity === identityKey(selectedDevice.identity) ? "Phone connected. Open a new shell to continue." :
      "Different phone. Reconnect the original phone to continue.";
  }
  if (connection.state === "device_mismatch") {
    return "Different phone. Reconnect the original phone to continue.";
  }
  if (["reconnecting", "disconnected", "no_device"].includes(connection.state)) {
    return "Phone disconnected. Reconnect it to open a new shell.";
  }
  return "Phone not verified. Verify the original phone before opening a new shell.";
}
function renderTerminal() {
  if (!termOpened) { initTerminal(); termOpened = true; }
  const panel = $("terminal");
  panel.hidden = !terminalVisible();
  panel.classList.toggle("expanded", power());
  $("dock-resize").hidden = power();
  if (!terminalVisible()) return;
  resizeDock(dockHeight);
  const tab = activeTab(), enabled = tabReady(tab);
  replace("term-tabs", [...tabs.values()].map(item => `<button type="button" role="tab" id="shell-tab-${item.id}"
    aria-controls="shell-panel" aria-selected="${item === tab}" tabindex="${item === tab ? 0 : -1}" data-act="shell-tab" data-key="shell-${item.id}"
    data-value="${item.id}" title="${escape(item.device + " · " + shellState[item.state])}">
    <i class="dot ${tabReady(item) ? "green" : ""}"></i>${escape(item.label)}${["disconnected", "closed", "failed"].includes(item.state) ? '<span class="tab-ended">· Read-only</span>' : ""}</button>`).join(""));
  replace("terminal-actions", button("New tab", "new-tab", { glyph: "plus", key: "new-shell", style: "term-new", attrs: 'aria-haspopup="dialog"' }) +
    (tab ? iconButton("Terminal options", "terminal-options", "tools", { style: "term-extra" }) : "") +
    (power() ? "" : iconButton("Hide Terminal", "hide-terminal", "close")));
  const pane = $("terminal-output"), transcript = $("terminal-transcript"), field = $("direct-command");
  if (tab) $("shell-panel").setAttribute("aria-labelledby", "shell-tab-" + tab.id);
  else $("shell-panel").removeAttribute("aria-labelledby");
  const kind = tab?.kind === "mac" ? "MAC ADB / PINNED TO" : "ANDROID DEVICE / " + (enabled ? "AUTHORIZED" : "BOUND TO");
  setText($("shell-context"), tab ? kind + " " + tab.device.toUpperCase() + (tab.serial ? " · " + tab.serial : "") : "NO SESSION");
  setText($("shell-state"), tab ? shellState[tab.state] : "");
  $("shell-state").classList.toggle("ready", enabled);
  const text = tab?.scrollback || "";
  const prompt = enabled && tab.kind === "phone" && !tab.direct && text.match(/(?:^|\n)([^\n]{0,120}[#$>] )$/)?.[1];
  setText(transcript, prompt ? text.slice(0, -prompt.length) : text);
  const hint = !tab ? (ready() ? "Open a new Phone Shell or Mac ADB tab." : "Verify your phone in Basic before opening a session.") :
    tab.state === "disconnected" ? retiredShellHint(tab) :
    tab.state === "starting" ? "Waiting for the phone shell to respond…" : tab.error || (tab.state === "closed" ? "Session ended. Scrollback retained." : "");
  const hintNode = $("shell-status");
  hintNode.hidden = !hint;
  setText(hintNode, hint);
  if (!enabled && document.activeElement === field) focusKey("shell-" + selectedTab) || focusKey("new-shell");
  $("shell-prompt").hidden = !enabled;
  field.disabled = !enabled;
  const previous = displayedTab;
  displayedTab = selectedTab;
  if (field.value !== (enabled ? tab.draft : "")) field.value = enabled ? tab.draft : "";
  if (enabled) {
    setText($("prompt-label"), tab.kind === "mac" ? "Mac ADB >" : tab.direct ? "›" : prompt || "$");
    field.setAttribute("aria-label", tab.kind === "mac" ? "Mac ADB prompt" : "Phone Shell prompt");
  }
  setText($("terminal-help"), tab?.kind === "mac" ?
    'Use pull "exact phone file" "Mac directory/", help, or exit.' :
    tab?.direct ? "Direct input sends keys to Android. Esc moves focus to the active tab." :
      "Phone Shell runs on Android. Use a Mac ADB tab to pull files to this Mac.");
  if (enabled && tab.focusOnReady) {
    tab.focusOnReady = false;
    if (document.activeElement === document.body || $("terminal").contains(document.activeElement)) focusPrompt();
  }
  if (modal === "term-split") {
    const panel = $("split-output");
    const other = tabs.get(panel?.dataset.tab);
    if (other) setText(panel, other.scrollback);
  }
  if (tab && (tab.scrollBottom || (previous !== selectedTab))) pane.scrollTop = tab.scrollBottom ? pane.scrollHeight : tab.scrollTop;
}

function focusPrompt() {
  if (!focusKey("direct-command")) focusKey("new-shell");
}
function selectTab(id, focus = true) {
  selectedTab = id;
  renderTerminal();
  if (focus) focusPrompt();
}
function requestResize() {
  clearTimeout(sizeTimer);
  sizeTimer = setTimeout(() => {
    const tab = activeTab(), pane = $("terminal-output");
    if (!terminalVisible() || !tabReady(tab) || tab.kind !== "phone" || !pane.clientWidth || !pane.clientHeight) return;
    const style = getComputedStyle(pane);
    const fontSize = parseFloat(style.fontSize), lineHeight = parseFloat(style.lineHeight);
    const columns = Math.max(1, Math.floor((pane.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight)) / (fontSize * .602)));
    const rows = Math.max(1, Math.floor(pane.clientHeight / (lineHeight || fontSize * 1.65)));
    const key = [tab.id, columns, rows].join(":");
    if (resizeKey === key) return;
    resizeKey = key;
    api("/api/terminal/resize", { id: tab.id, generation: tab.generation, columns, rows }).catch(error => {
      if (error.status !== 409) announce(error.message);
    });
  }, 100);
}

function queuePhone(tab, data, action = "input") {
  const channel = tab.channels;
  if (!tabReady(tab) || channel.closed) return;
  if (channel.pending >= 256) { announce("Wait for the phone shell to accept the queued keys."); return; }
  channel.pending++;
  channel.tail = channel.tail.then(async () => {
    if (!tabReady(tab) || channel.closed) return;
    try {
      await api("/api/terminal/" + action, { id: tab.id, generation: tab.generation, data });
    } catch (error) {
      channel.closed = true;
      tab.draft = ""; tab.direct = false;
      if (error.status !== 409) {
        announce(error.message + " Queued input was discarded.");
        tab.channels = { tail: Promise.resolve(), pending: 0, closed: false };
      }
      renderTerminal();
    }
  }).finally(() => { channel.pending--; });
}

function historyKey(tab, up) {
  const history = tab.kind === "mac" ? tab.localHistory : tab.history;
  if (!history.length) return;
  if (tab.historyIndex === null) {
    tab.historyDraft = tab.draft;
    tab.historyIndex = history.length;
  }
  tab.historyIndex = Math.max(0, Math.min(history.length, tab.historyIndex + (up ? -1 : 1)));
  tab.draft = history[tab.historyIndex] ?? tab.historyDraft;
  renderTerminal();
}
function terminalKey(event) {
  const tab = activeTab();
  if (event.key === "Escape") {
    event.preventDefault(); focusKey("shell-" + selectedTab) || focusKey("new-shell"); return;
  }
  if (!tabReady(tab) || event.isComposing || event.metaKey || event.altKey || (event.key === "Tab" && event.shiftKey)) return;
  const key = event.key;
  if (event.ctrlKey && key.toLowerCase() === "c") {
    event.preventDefault(); interruptTab(tab).catch(fail); return;
  }
  if (event.ctrlKey && key.toLowerCase() === "v") return;
  const isPrompt = event.target === $("direct-command");
  if (isPrompt && !tab.direct && ["ArrowUp", "ArrowDown"].includes(key)) {
    event.preventDefault(); historyKey(tab, key === "ArrowUp"); return;
  }
  if (tab.kind === "mac" || isPrompt && !tab.direct && !event.ctrlKey && key !== "Tab") return;
  const keys = { Enter: "\n", Backspace: "\x7f", Delete: "\x1b[3~", Tab: "\t", ArrowUp: "\x1b[A",
    ArrowDown: "\x1b[B", ArrowLeft: "\x1b[D", ArrowRight: "\x1b[C", Home: "\x1b[H", End: "\x1b[F" };
  const control = event.ctrlKey && /^[a-z]$/i.test(key) ? String.fromCharCode(key.toUpperCase().charCodeAt(0) - 64) : null;
  const data = control ?? keys[key] ?? (!isPrompt && !event.ctrlKey && [...key].length === 1 ? key : null);
  if (data == null) return;
  event.preventDefault();
  const prefix = isPrompt && !tab.direct && key === "Tab" ? tab.draft : "";
  if (prefix) tab.draft = "";
  if (isPrompt && key === "Tab") tab.direct = true;
  queuePhone(tab, prefix + data);
  if (tab.direct && key === "Enter") tab.direct = false;
  renderTerminal();
}

async function interruptTab(tab) {
  if (!tabReady(tab)) return;
  tab.draft = ""; tab.direct = false; tab.historyIndex = null;
  if (tab.kind === "phone") queuePhone(tab, "", "interrupt");
  else {
    const operation = await api("/api/mac-adb/interrupt", { tab: tab.id, generation: tab.generation });
    if (operation.ok) appendMac(tab, "^C · Stopping this tab’s copy…");
  }
  renderTerminal();
}
async function runCommand({ command }) {
  const tab = activeTab();
  if (!tabReady(tab)) return;
  tab.draft = ""; tab.historyIndex = null; tab.scrollBottom = true;
  if (tab.kind === "phone") {
    queuePhone(tab, command + "\n");
    renderTerminal();
    $("direct-command").focus();
    return;
  }
  if (!command) return;
  tab.localHistory.push(command);
  appendMac(tab, "Mac ADB > " + command);
  renderTerminal();
  try {
    const response = await api("/api/mac-adb/command", { command, tab: tab.id, generation: tab.generation });
    if (!tabReady(tab)) return;
    if (response.review) macReview(response);
    else if (response.closed) tab.state = "closed";
    else if (response.message) appendMac(tab, response.message);
  } catch (error) {
    appendMac(tab, "Error · " + error.message);
  }
  renderTerminal();
}
function appendMac(tab, text) {
  tab.scrollback = (tab.scrollback + (tab.scrollback ? "\n" : "") + text).slice(-120000);
}
function recordMacJob(id, job) {
  const tab = tabs.get(id);
  if (tab) {
    tab.activeJob = job;
    appendMac(tab, "Reviewed copy queued.");
  }
}
async function updateMacResults() {
  for (const tab of tabs.values()) {
    if (!tab.activeJob) continue;
    const job = transfers.find(item => item.id === tab.activeJob);
    if (!job || liveTransfer.has(job.state)) continue;
    const result = await api("/api/transfers?id=" + encodeURIComponent(job.id));
    const saved = result.files.find(file => ["copied", "reused"].includes(file.result.status));
    if (saved) appendMac(tab, "Saved to " + result.scope.destination + "/" + saved.result.local_rel + "\nRecorded in Transfers.");
    else appendMac(tab, transferTitle(job) + " · " + (latest(job).detail || result.files[0]?.result?.detail || "See Transfers for details."));
    tab.activeJob = null;
  }
}
function newTabDialog() {
  showModal("New terminal tab", "Keep separate work in independent sessions.",
    (!ready() ? notice("Verify the phone first", "Open Basic and connect the phone you intend to use.", "warning") : "") +
    actions(button("Phone Shell", "phone-shell", { glyph: "terminal", disabled: !ready(), style: "primary" }),
      button("Mac ADB", "mac-authorize", { glyph: "mac", disabled: !ready() })), "new-tab");
}
async function newPhoneShell(_value, control) {
  if (!ready() || control.disabled) return;
  control.disabled = true;
  const bound = generation(), device = model(selectedDevice), serial = selectedDevice.serial;
  const identity = identityKey(selectedDevice.identity);
  try {
    const session = await api("/api/terminal/new", { generation: bound });
    const tab = tabs.get(session.id) || addTab(session.id, "phone", { device, serial, generation: bound, identity });
    tab.focusOnReady = true;
    dismissModal(false);
    selectTab(tab.id);
    await tick();
  } finally { if (control.isConnected) control.disabled = false; }
}
async function newMacTab() {
  const bound = generation();
  const serial = selectedDevice?.serial, identity = selectedDevice && identityKey(selectedDevice.identity);
  const response = await api("/api/mac-adb/new", { generation: bound, authorized: true });
  const tab = addTab(response.id, "mac", { device: response.phone, serial, generation: bound, identity, state: "ready" });
  if (bound !== generation()) tab.state = "disconnected";
  dismissModal(false);
  selectTab(tab.id);
}
function terminalOptions() {
  const tab = activeTab();
  if (!tab) return;
  const extra = tab.kind === "phone" ? actions(button("Search output", "search-terminal"),
    button("Export output", "export-terminal"), button("Clear command history", "erase-history"),
    button("Split view", "split-terminal", { disabled: tabs.size < 2 }),
    button("Close shell", "close-shell", { disabled: !tabReady(tab) && tab.state !== "starting" })) :
    actions(button("Export output", "export-terminal"), button("Close tab", "close-shell", { disabled: !tabReady(tab) }));
  showModal("Terminal options", tab.label, actions(
    button("Interrupt", "interrupt-shell", { disabled: !tabReady(tab) }),
    tab.kind === "phone" ? button(tab.direct ? "Use inline editing" : "Direct input", "direct-mode", { disabled: !tabReady(tab) }) : "") + extra);
}
const terminalActions = {
  "terminal-toggle": () => { drawer = !drawer; render(); if (drawer) focusPrompt(); },
  "hide-terminal": () => { drawer = false; render(); focusKey("terminal-toggle"); },
  "new-tab": newTabDialog,
  "phone-shell": newPhoneShell,
  "mac-authorize": () => showModal("Authorize Mac ADB", "Only pull exact files you have permission to copy.",
    form("authorize-mac", '<label class="ack"><input type="checkbox" name="authorization" required><span>I own this phone or have explicit authorization.</span></label>', "Open Mac ADB")),
  "shell-tab": selectTab,
  "terminal-options": terminalOptions,
  "interrupt-shell": () => { dismissModal(); return interruptTab(activeTab()); },
  "direct-mode": () => {
    const tab = activeTab(); tab.direct = !tab.direct;
    if (tab.direct && tab.draft) { queuePhone(tab, tab.draft); tab.draft = ""; }
    dismissModal(false); renderTerminal(); focusPrompt();
  },
  "close-shell": async () => {
    const tab = activeTab();
    if (tab.kind === "mac") await runCommand({ command: "exit" });
    else await api("/api/terminal/close", { id: tab.id });
    dismissModal(); await tick();
  },
  "search-terminal": () => showModal("Search output", activeTab().label, form("terminal-search", formField("Find in transcript", "query"), "Find")),
  "export-terminal": () => download(activeTab().label + ".txt", activeTab().scrollback),
  "erase-history": async () => { await api("/api/terminal/clear_history", { id: activeTab().id }); dismissModal(); await tick(); },
  "split-terminal": () => {
    const other = [...tabs.values()].find(tab => tab !== activeTab());
    showModal("Split view", other.label, `<pre class="operation-output" id="split-output" data-tab="${escape(other.id)}">${escape(other.scrollback)}</pre>`, "term-split", true);
  },
};
const terminalForms = {
  "terminal-command": runCommand,
  "authorize-mac": ({ authorization }) => { if (authorization === "on") return newMacTab(); },
  "terminal-search": ({ query }) => showModal("Search results", activeTab().label, '<pre class="operation-output">' +
    escape(activeTab().scrollback.split("\n").filter(line => line.toLowerCase().includes(query.toLowerCase())).join("\n") || "No matches") + '</pre>'),
};

document.addEventListener("keydown", event => {
  const tab = event.target.closest('#term-tabs [role="tab"]');
  if (!tab || !["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
  const buttons = [...$("term-tabs").querySelectorAll("button")];
  const index = buttons.indexOf(tab);
  const next = ({ Home: 0, End: buttons.length - 1, ArrowLeft: (index + buttons.length - 1) % buttons.length,
    ArrowRight: (index + 1) % buttons.length })[event.key];
  event.preventDefault();
  selectTab(buttons[next].dataset.value, false);
  focusKey(buttons[next].dataset.key);
});
