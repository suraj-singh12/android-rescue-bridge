const tabs = new Map();
const shellState = { starting: "Starting…", ready: "Ready", failed: "Couldn’t start", disconnected: "Disconnected", closed: "Closed" };
let selectedTab = "", displayedTab = "", termOpened = false, shellCounter = 0, macCounter = 0;
let sizeTimer, previewTimer, outputPolling = false;
let shellsRefreshing = false;
const activeTab = () => tabs.get(selectedTab);
const tabReady = tab => Boolean(tab && ready() && tab.state === "ready" && tab.generation === generation());
const activeMacTab = () => [...tabs.values()].find(tab => tab.kind === "mac" && tabReady(tab) && !tab.activeJob);

function addTab(id, kind, values) {
  const tab = {
    id, kind, state: "starting", label: kind === "mac" ? "Mac ADB " + ++macCounter : "Phone Shell " + ++shellCounter,
    draft: "", scrollback: "", localHistory: [], historyIndex: null, offset: 0, outputState: "starting",
    scrollBottom: true, scrollTop: 0, channels: { pending: "", sending: false, closed: false },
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
    tab.state = row.state;
    tab.error = row.error;

  }
  for (const tab of tabs.values()) {
    if (tab.kind === "mac" && tab.state === "ready" && (!ready() || tab.generation !== generation())) {
      tab.state = "disconnected";
      appendMac(tab, "[Disconnected · scrollback retained]");
    }
    if (["closed", "disconnected", "failed"].includes(tab.state) ||
        Number.isInteger(generation()) && tab.generation !== generation()) {
      tab.draft = ""; stopPhoneInput(tab);
    }
  }
  if (!selectedTab && rows.length) selectedTab = rows[0].id;
}

async function refreshShells() {
  if (shellsRefreshing) return;
  shellsRefreshing = true;
  try {
    const { sessions } = await api("/api/terminal/list?summary=1");
    updatePhoneTabs(sessions);
    renderTerminal();
  } catch (error) {
    announce(error.message);
  } finally {
    shellsRefreshing = false;
  }
}

function initTerminal() {
  $("terminal").innerHTML = `<div class="dock-resize" id="dock-resize" role="separator" aria-label="Terminal dock height" aria-orientation="horizontal"
      aria-valuemin="224" tabindex="0" data-key="dock-size"><span></span></div>
    <div class="terminal-tabs-line" id="terminal-toolbar" tabindex="-1">
      <div role="tablist" aria-label="Shell sessions" class="terminal-tabs" id="term-tabs"></div>
      <div class="terminal-actions" id="terminal-actions"></div></div>
    <div class="shell-area" id="shell-panel" role="tabpanel">
      <div class="shell-context"><span id="shell-context"></span><span class="shell-state" id="shell-state"></span></div>
      <div id="phone-screen" class="phone-screen" hidden></div>
      <p id="phone-status" class="phone-status" role="status" hidden></p>
      <div class="shell-screen" id="terminal-output" aria-label="Mac ADB output" tabindex="0" data-key="terminal-output">
        <pre id="terminal-transcript"></pre><p id="shell-status" class="shell-status" hidden></p>
        <form class="prompt" id="shell-prompt" data-form="terminal-command" hidden>
          <label for="direct-command" aria-hidden="true" id="prompt-label"></label>
          <input id="direct-command" name="command" type="text" data-key="direct-command" aria-describedby="terminal-help"
            autocomplete="off" autocapitalize="off" spellcheck="false"></form></div>
      <div class="terminal-footer" id="terminal-hint"><span id="terminal-help"></span>
        <span class="key-hint">↑↓ history · Ctrl+C interrupt · Esc to tabs</span></div></div>`;
  new ResizeObserver(requestResize).observe($("phone-screen"));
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
    tab.draft = event.target.value;
  });
  $("terminal-output").addEventListener("keydown", macKey);
}

const dockMax = () => Math.max(224, Math.min(530, Math.round(innerHeight * .65)));
function resizeDock(height) {
  dockHeight = Math.min(Math.max(height, 224), dockMax());
  $("terminal").style.setProperty("--dock-height", dockHeight + "px");
  $("dock-resize").setAttribute("aria-valuenow", dockHeight);
  $("dock-resize").setAttribute("aria-valuemax", dockMax());
  $("dock-resize").setAttribute("aria-valuetext", dockHeight + " pixels");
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
  setText($("shell-state"), tab ? (tab.gap || tab.inputError ? "Read-only view" : shellState[tab.state]) : "");
  $("shell-state").classList.toggle("ready", enabled && !tab.gap && !tab.inputError);
  const phone = tab?.kind === "phone";
  const host = $("phone-screen");
  host.hidden = !phone;
  pane.hidden = phone;
  if (phone && !tab.term) openEmulator(tab);
  for (const item of tabs.values()) if (item.mount) item.mount.hidden = item !== tab;
  if (phone) tab.term.options.disableStdin = !enabled || tab.channels.closed || Boolean(tab.gap);

  const hint = !tab ? (ready() ? "Open a new Phone Shell or Mac ADB tab." : "Verify your phone in Basic before opening a session.") :
    tab.gap ? "Some output is no longer available. Open a fresh shell for interactive use. You can export retained text." :
    tab.inputError || (tab.state === "disconnected" ? retiredShellHint(tab) :
    tab.state === "starting" ? "Waiting for the phone shell to respond…" :
    tab.error || (tab.state === "closed" ? "Session ended. Scrollback retained." : ""));
  const hintNode = $(phone ? "phone-status" : "shell-status");
  $("phone-status").hidden = !phone || !hint;
  hintNode.hidden = !hint;
  setText(hintNode, hint);
  setText(transcript, phone ? "" : tab?.scrollback || "");
  $("shell-prompt").hidden = !enabled || phone;
  field.disabled = !enabled || phone;
  const previous = displayedTab;
  displayedTab = selectedTab;
  if (field.value !== (enabled && !phone ? tab.draft : "")) field.value = enabled && !phone ? tab.draft : "";
  if (enabled && !phone) {
    setText($("prompt-label"), "Mac ADB >");
    field.setAttribute("aria-label", "Mac ADB prompt");
  }
  setText($("terminal-help"), tab?.kind === "mac" ?
    'Use pull "exact phone file" "Mac directory/", help, or exit.' :
    "Phone Shell runs on Android. F6 moves focus to the session tabs.");
  if (enabled && tab.focusOnReady) {
    tab.focusOnReady = false;
    if (document.activeElement === document.body || $("terminal").contains(document.activeElement)) focusPrompt();
  }
  if (phone && previous !== selectedTab) requestResize();
  if (tab && !phone && (tab.scrollBottom || previous !== selectedTab))
    pane.scrollTop = tab.scrollBottom ? pane.scrollHeight : tab.scrollTop;
}

function openEmulator(tab) {
  const term = new Terminal({
    fontFamily: 'ui-monospace, "SFMono-Regular", Consolas, monospace',
    fontSize: 13, lineHeight: 1.2, scrollback: 3000, cursorBlink: true,
    theme: { background: "#142a22", foreground: "#e4f2eb", cursor: "#c5e9d7", selectionBackground: "#3b6354" },
    windowOptions: {}, screenReaderMode: true,
  });
  tab.mount = document.createElement("div");
  tab.mount.className = "phone-emulator";
  $("phone-screen").append(tab.mount);
  tab.term = term;
  tab.fit = new FitAddon.FitAddon();
  term.loadAddon(tab.fit);
  for (const code of [0, 1, 2, 4, 8, 9, 10, 11, 12, 52, 104, 110, 111, 112])
    term.parser.registerOscHandler(code, () => true);
  // Historical output may contain terminal queries. Rebuilding the grid must
  // not send their answers to a process that did not request them.
  for (const id of [{ final: "c" }, { prefix: ">", final: "c" }, { final: "n" },
    { prefix: "?", final: "n" }, { intermediates: "$", final: "p" },
    { prefix: "?", intermediates: "$", final: "p" }])
    term.parser.registerCsiHandler(id, () => !tab.liveOutput);
  term.parser.registerDcsHandler({ intermediates: "$", final: "q" }, () => !tab.liveOutput);
  term.open(tab.mount);
  tab.fit.fit();
  term.textarea.setAttribute("aria-label", "Phone Shell input");
  term.attachCustomKeyEventHandler(event => {
    if (event.type !== "keydown") return true;
    if (event.key === "F6" || (event.key === "Tab" && event.shiftKey)) {
      event.preventDefault();
      focusKey("shell-" + tab.id);
      return false;
    }
    return true;
  });
  term.onData(data => queuePhone(tab, data));
  readPhoneOutput();
}

async function readPhoneOutput() {
  if (outputPolling) return;
  outputPolling = true;
  try {
    while (true) {
      const tracked = [...tabs.values()].filter(tab => tab.term && !tab.gap && !tab.outputEnded);
      if (!tracked.length) return;
      const cursors = tracked.map(tab => ({
        id: tab.id, generation: tab.generation, offset: tab.offset, state: tab.outputState,
      }));
      try {
        const response = await api("/api/terminal/output", { cursors });
        let changed = false;
        await Promise.all(response.sessions.map(async row => {
          const tab = tabs.get(row.id);
          if (!tab?.term) return;
          if (row.gap) {
            tab.gap = true;
            stopPhoneInput(tab);
            changed = true;
            return;
          }
          if (row.data) {
            const bytes = Uint8Array.from(atob(row.data), character => character.charCodeAt(0));
            if (row.offset !== tab.offset + bytes.length) {
              tab.gap = true;
              stopPhoneInput(tab);
              changed = true;
              return;
            }
            // The next cursor acknowledges parsing, not merely receipt.
            await new Promise(resolve => {
              tab.finishWrite = resolve;
              tab.term.write(bytes, resolve);
            });
            tab.finishWrite = null;
            tab.offset = row.offset;
            updateSplitPreview(tab);
          }
          if (tab.state !== row.state && (tab.state === "starting" || tab.state === "ready")) {
            tab.state = row.state;
            changed = true;
          }
          tab.outputState = row.state;
          tab.liveOutput ||= row.offset === row.head;
          tab.outputEnded = !["starting", "ready"].includes(row.state) && row.offset === row.head;
        }));
        if (changed) renderTerminal();
      } catch (error) {
        await new Promise(resolve => setTimeout(resolve, 400));
      }
    }
  } finally {
    outputPolling = false;
  }
}

function focusPrompt() {
  const tab = activeTab();
  if (tab?.term) tab.term.focus();
  else if (!focusKey("direct-command")) focusKey("new-shell");
}
function selectTab(id, focus = true) {
  selectedTab = id;
  renderTerminal();
  $("shell-tab-" + id)?.scrollIntoView({ block: "nearest", inline: "nearest" });
  if (focus) focusPrompt();
}
function requestResize() {
  clearTimeout(sizeTimer);
  sizeTimer = setTimeout(() => {
    const tab = activeTab();
    if (!terminalVisible() || !tab?.fit || !tab.mount.clientWidth || !tab.mount.clientHeight) return;
    tab.fit.fit();
    if (!tabReady(tab)) return;
    const { cols: columns, rows } = tab.term;
    tab.requestedSize = { columns, rows, key: columns + ":" + rows };
    resizePhone(tab);
  }, 35);
}

async function resizePhone(tab) {
  if (tab.resizing) return;
  tab.resizing = true;
  try {
    while (tabReady(tab) && tab.requestedSize.key !== tab.geometry) {
      const { columns, rows, key } = tab.requestedSize;
      await api("/api/terminal/resize", { id: tab.id, generation: tab.generation, columns, rows });
      tab.geometry = key;
    }
  } catch (error) {
    if (error.status !== 409) announce(error.message);
  } finally {
    tab.resizing = false;
  }
}

function stopPhoneInput(tab) {
  tab.channels.closed = true;
  tab.channels.pending = "";
}
function queuePhone(tab, data) {
  const channel = tab.channels;
  if (!tabReady(tab) || channel.closed) return;
  if (channel.pending.length + data.length > 64 * 1024) {
    announce("This paste exceeds the Phone Shell input queue. Paste a smaller selection.");
    return;
  }
  channel.pending += data;
  if (!channel.sending) {
    channel.sending = true;
    queueMicrotask(() => sendPhoneInput(tab));
  }
}
async function sendPhoneInput(tab) {
  const channel = tab.channels;
  try {
    while (tabReady(tab) && !channel.closed && channel.pending) {
      let length = Math.min(4096, channel.pending.length);
      const end = channel.pending.charCodeAt(length - 1);
      if (end >= 0xD800 && end <= 0xDBFF && length < channel.pending.length) length--;
      const data = channel.pending.slice(0, length);
      channel.pending = channel.pending.slice(length);
      await api("/api/terminal/input", { id: tab.id, generation: tab.generation, data });
    }
  } catch {
    // A lost response cannot tell us whether the PTY received those bytes.
    stopPhoneInput(tab);
    tab.inputError = "Input delivery could not be confirmed. Open a fresh shell to continue.";
    renderTerminal();
  } finally {
    channel.sending = false;
  }
}

function historyKey(tab, up) {
  const history = tab.localHistory;
  if (!history.length) return;
  if (tab.historyIndex === null) {
    tab.historyDraft = tab.draft;
    tab.historyIndex = history.length;
  }
  tab.historyIndex = Math.max(0, Math.min(history.length, tab.historyIndex + (up ? -1 : 1)));
  tab.draft = history[tab.historyIndex] ?? tab.historyDraft;
  renderTerminal();
}
function macKey(event) {
  const tab = activeTab();
  if (tab?.kind !== "mac" || !tabReady(tab) || event.isComposing) return;
  if (event.key === "Escape") {
    event.preventDefault();
    focusKey("shell-" + selectedTab);
  } else if (event.ctrlKey && event.key.toLowerCase() === "c") {
    event.preventDefault();
    interruptTab(tab).catch(fail);
  } else if (event.target === $("direct-command") && ["ArrowUp", "ArrowDown"].includes(event.key)) {
    event.preventDefault();
    historyKey(tab, event.key === "ArrowUp");
  }
}

async function interruptTab(tab) {
  if (!tabReady(tab)) return;
  tab.draft = ""; tab.historyIndex = null;
  if (tab.kind === "phone") {
    if (tab.channels.closed) await api("/api/terminal/interrupt", { id: tab.id, generation: tab.generation });
    else queuePhone(tab, "\x03");
  }
  else {
    const operation = await api("/api/mac-adb/interrupt", { tab: tab.id, generation: tab.generation });
    if (operation.ok) appendMac(tab, "^C · Stopping this tab’s copy…");
  }
  renderTerminal();
}
async function runCommand({ command }) {
  const tab = activeTab();
  if (!tabReady(tab) || tab.kind !== "mac") return;
  tab.draft = ""; tab.historyIndex = null; tab.scrollBottom = true;
  if (!command) return;
  tab.localHistory.push(command);
  if (tab.localHistory.length > 200) tab.localHistory.shift();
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
  updateSplitPreview(tab);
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
    await refreshShells();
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
async function retainedText(tab) {
  if (tab.kind === "mac") return tab.scrollback;
  if (tab.term && !tab.gap) {
    const buffer = tab.term.buffer.active;
    const lines = [];
    for (let i = 0; i < buffer.length; i++) lines.push(buffer.getLine(i).translateToString(true));
    return lines.join("\n").trimEnd();
  }
  const result = await api("/api/terminal/transcript?id=" + encodeURIComponent(tab.id) + "&generation=" + tab.generation);
  return result.scrollback;
}
function updateSplitPreview(tab) {
  const preview = $("split-output");
  if (!preview || preview.dataset.tab !== tab.id || previewTimer) return;
  previewTimer = setTimeout(async () => {
    previewTimer = null;
    if (preview.isConnected) setText(preview, await retainedText(tab));
  }, 150);
}
function terminalOptions() {
  const tab = activeTab();
  if (!tab) return;
  const live = ["starting", "ready"].includes(tab.state);
  const extra = tab.kind === "phone" ? actions(button("Search output", "search-terminal"),
    button("Export output", "export-terminal"),
    button("Clear recorded command history", "erase-history"),
    button("Split view", "split-terminal", { disabled: tabs.size < 2 }),
    live ? button("Close shell", "close-shell") : button("Remove tab", "remove-shell")) :
    actions(button("Export output", "export-terminal"),
      live ? button("Close tab", "close-shell") : button("Remove tab", "remove-shell"));
  showModal("Terminal options", tab.label, actions(button("Interrupt", "interrupt-shell", { disabled: !tabReady(tab) })) + extra);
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
  "close-shell": async () => {
    const tab = activeTab();
    if (tab.kind === "mac") await runCommand({ command: "exit" });
    else await api("/api/terminal/close", { id: tab.id });
    dismissModal();
    await refreshShells();
  },
  "remove-shell": async () => {
    const tab = activeTab();
    if (tab.kind === "phone") await api("/api/terminal/remove", { id: tab.id });
    tab.finishWrite?.();
    tab.term?.dispose();
    tab.mount?.remove();
    tabs.delete(tab.id);
    selectedTab = tabs.keys().next().value || "";
    dismissModal(false);
    renderTerminal();
    focusPrompt();
  },
  "search-terminal": () => showModal("Search output", activeTab().label, form("terminal-search", formField("Find in transcript", "query"), "Find")),
  "erase-history": async () => {
    await api("/api/terminal/clear_history", { id: activeTab().id });
    dismissModal();
    announce("Recorded input history cleared. Android shell history is managed on the phone.");
  },
  "export-terminal": async () => {
    const tab = activeTab();
    download(tab.label + ".txt", await retainedText(tab));
  },
  "split-terminal": async () => {
    const other = [...tabs.values()].find(tab => tab !== activeTab());
    showModal("Split view", other.label, `<pre class="operation-output" id="split-output" data-tab="${escape(other.id)}">${escape(await retainedText(other))}</pre>`, "term-split", true);
  },
};
const terminalForms = {
  "terminal-command": runCommand,
  "authorize-mac": ({ authorization }) => { if (authorization === "on") return newMacTab(); },
  "terminal-search": async ({ query }) => {
    const tab = activeTab();
    const matches = (await retainedText(tab)).split("\n").filter(line => line.toLowerCase().includes(query.toLowerCase()));
    showModal("Search results", tab.label, '<pre class="operation-output">' + escape(matches.slice(0, 200).join("\n") || "No matches") + '</pre>');
  },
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

refreshShells();
setInterval(refreshShells, 1400);
