const tabs = new Map();
const shellState = { starting: "Starting…", ready: "Ready", failed: "Couldn’t start", disconnected: "Disconnected", closed: "Closed" };
let selectedTab = "", displayedTab = "", termOpened = false, shellCounter = 0, macCounter = 0;
let sizeTimer, previewTimer, outputPolling = false;
let shellsRefreshing = false;
const activeTab = () => tabs.get(selectedTab);
const tabReady = tab => Boolean(tab && ready() && tab.state === "ready" && tab.generation === generation());
const activeMacTab = () => [...tabs.values()].find(tab => tab.kind === "mac" && tabReady(tab) && !tab.activeJob && !tab.task && !tab.authorize);
const MAC_HELP = 'pull "exact phone file" "Mac directory/"\nExample: pull "/sdcard/Music/Song.mp3" "~/Downloads/Rescue/"\nUse an existing Mac folder. Type help or exit.\nMac files only in Mac ADB:\npush "/absolute/file or folder" "/sdcard/Download/"\ninstall "/absolute/app.apk"\ninstall-multiple "/absolute/base.apk" "/absolute/split.apk"';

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
    const device = connection.devices?.find(item => item.serial === row.serial);
    if (!tab) tab = addTab(row.id, "phone", {
      device: model(device || { serial: row.serial }),
      serial: row.serial, generation: row.connection_generation,
    });
    if (ready() && row.connection_generation === generation() && row.serial === selectedDevice.serial) {
      tab.identity = identityKey(selectedDevice.identity);
      tab.device = model(selectedDevice);
    }
    tab.state = row.state;
    tab.error = row.error;

  }
  for (const tab of tabs.values()) {
    if (tab.kind === "mac" && tab.state === "ready" && (!ready() || tab.generation !== generation())) {
      tab.state = "disconnected";
      clearMacTask(tab);
      tab.authorize = false;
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
    <div id="terminal-menu" class="terminal-menu" role="menu" hidden></div>
    <div class="shell-area" id="shell-panel" role="tabpanel">
      <div class="shell-context"><span id="shell-context"></span><span class="shell-state" id="shell-state"></span></div>
      <div id="terminal-inline" class="terminal-inline" hidden></div>
      <pre id="split-output" class="terminal-split" aria-label="Other session output" tabindex="0" hidden></pre>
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
  $("terminal-menu").addEventListener("keydown", terminalMenuKey);
  document.addEventListener("pointerdown", event => {
    if (terminalMenu && !event.target.closest("#terminal-menu, [data-key=" + terminalMenu.anchor + "]")) closeTerminalMenu(false);
  });
  window.addEventListener("resize", () => { if (terminalMenu) placeTerminalMenu(); });
}

const dockMax = () => Math.max(224, Math.min(530, Math.round(innerHeight * .65)));
function resizeDock(height) {
  dockHeight = Math.min(Math.max(height, 224), dockMax());
  $("terminal").style.setProperty("--dock-height", dockHeight + "px");
  $("dock-resize").setAttribute("aria-valuenow", dockHeight);
  $("dock-resize").setAttribute("aria-valuemax", dockMax());
  $("dock-resize").setAttribute("aria-valuetext", dockHeight + " pixels");
  if (terminalMenu) requestAnimationFrame(placeTerminalMenu);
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
let shownTab = "";
function renderTerminal() {
  if (!termOpened) { initTerminal(); termOpened = true; }
  const panel = $("terminal");
  panel.hidden = !terminalVisible();
  panel.classList.toggle("expanded", power());
  $("dock-resize").hidden = power();
  if (!terminalVisible()) { closeTerminalMenu(false); return; }
  resizeDock(dockHeight);
  const tab = activeTab(), enabled = tabReady(tab);
  const ended = { disconnected: "Disconnected", closed: "Closed", failed: "Couldn’t start" };
  replace("term-tabs", [...tabs.values()].map(item => `<span class="term-tab${item === tab ? " selected" : ""}" role="presentation">
    <button type="button" role="tab" id="shell-tab-${item.id}"
    aria-controls="shell-panel" aria-selected="${item === tab}" tabindex="${item === tab ? 0 : -1}" data-act="shell-tab" data-key="shell-${item.id}"
    data-value="${item.id}" title="${escape(item.device + " · " + shellState[item.state])}">
    <i class="dot ${tabReady(item) ? "green" : ""}"></i>${escape(item.label)}${ended[item.state] ? `<span class="tab-ended">· ${ended[item.state]}</span>` : ""}</button>
    <button type="button" class="tab-close" data-act="tab-close" data-value="${item.id}" data-key="close-${item.id}"
      tabindex="${item === tab ? 0 : -1}" aria-label="Close ${escape(item.label)}" title="Close ${escape(item.label)}">${icon("close")}</button></span>`).join(""));
  if (tab && shownTab !== tab.id + ":" + tabs.size) {
    shownTab = tab.id + ":" + tabs.size;
    $("term-tabs").querySelector(".term-tab.selected")?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }
  const menuAttrs = anchor => `aria-haspopup="menu" aria-controls="terminal-menu" aria-expanded="${terminalMenu?.anchor === anchor}"`;
  replace("terminal-actions", button("New tab", "new-tab", { glyph: "plus", key: "new-shell", style: "term-new", attrs: menuAttrs("new-shell") }) +
    (tab ? iconButton("Terminal options", "terminal-options", "tools", { key: "term-options", attrs: menuAttrs("term-options") }) : "") +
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
  field.readOnly = Boolean(tab?.task && !tab.task.approval || tab?.activeJob || tab?.sendingCommand);
  const previous = displayedTab;
  displayedTab = selectedTab;
  if (field.value !== (enabled && !phone ? tab.draft : "")) field.value = enabled && !phone ? tab.draft : "";
  if (enabled && !phone) {
    const approval = tab.authorize || tab.task?.approval;
    setText($("prompt-label"), approval ? "[y/N] >" : "Mac ADB >");
    field.setAttribute("aria-label", approval ? "Mac ADB confirmation" : "Mac ADB prompt");
  }
  setText($("terminal-help"), tab?.kind === "mac" ?
    'Use pull, push, install, install-multiple, help or exit.' :
    "Phone Shell runs on Android. F6 moves focus to the session tabs.");
  if (enabled && tab.focusOnReady) {
    tab.focusOnReady = false;
    if (document.activeElement === document.body || $("terminal").contains(document.activeElement)) focusPrompt();
  }
  if (phone && previous !== selectedTab) requestResize();
  renderTerminalInline(tab);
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
  closeTerminalMenu(false);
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
function clearMacTask(tab) {
  clearTimeout(tab.task?.timer);
  tab.task = null;
  tab.draft = "";
  tab.historyIndex = null;
}
function macKey(event) {
  const tab = activeTab();
  if (tab?.kind !== "mac" || !tabReady(tab) || event.isComposing) return;
  if (event.key === "Escape") {
    event.preventDefault();
    focusKey("shell-" + selectedTab);
  } else if (event.ctrlKey && event.key.toLowerCase() === "c") {
    event.preventDefault();
    interruptTab(tab).catch(error => {
      appendMac(tab, "Error · " + error.message);
      renderTerminal();
    });
  } else if (!tab.authorize && !tab.task && !tab.activeJob &&
      event.target === $("direct-command") && ["ArrowUp", "ArrowDown"].includes(event.key)) {
    event.preventDefault();
    historyKey(tab, event.key === "ArrowUp");
  }
}

async function interruptTab(tab) {
  if (!tabReady(tab)) return;
  tab.draft = "";
  tab.historyIndex = null;
  if (tab.kind === "phone") {
    if (tab.channels.closed) await api("/api/terminal/interrupt", { id: tab.id, generation: tab.generation });
    else queuePhone(tab, "\x03");
  } else if (tab.authorize) {
    tab.authorize = false;
    tab.state = "closed";
    appendMac(tab, "^C · Opening Mac ADB cancelled.");
  } else if (tab.task || tab.activeJob) {
    const task = tab.task;
    appendMac(tab, task ? "^C · Stopping this request…" : "^C · Stopping this tab’s operation…");
    renderTerminal();
    await api("/api/mac-adb/interrupt", { tab: tab.id, generation: tab.generation,
      ...(task ? { request: task.id } : {}) });
    if (task && tab.task === task) {
      clearMacTask(tab);
      appendMac(tab, "Request cancelled.");
    }
  }
  renderTerminal();
}
async function authorizeMacTab(tab, answer) {
  if (!["y", "yes", "n", "no", ""].includes(answer)) {
    appendMac(tab, "Type y or yes to open this tab, or press Enter to cancel.");
    return;
  }
  if (answer === "" || answer.startsWith("n")) {
    tab.authorize = false;
    tab.state = "closed";
    appendMac(tab, "Opening Mac ADB cancelled.");
    return;
  }
  const response = await api("/api/mac-adb/new", { generation: tab.generation });
  if (!tabReady(tab) || !tab.authorize || !tabs.has(tab.id)) {
    await api("/api/mac-adb/close", { generation: tab.generation, tab: response.id }).catch(() => {});
    return;
  }
  const previous = tab.id;
  tab.authorize = false;
  tab.id = response.id;
  tabs.delete(previous);
  tabs.set(tab.id, tab);
  if (selectedTab === previous) {
    selectedTab = tab.id;
    tab.focusOnReady = true;
  }
  appendMac(tab, MAC_HELP);
}
async function confirmMac(tab, task, answer) {
  const result = await api("/api/mac-adb/confirm", {
    generation: tab.generation, tab: tab.id, review: task.approval, response: answer,
  });
  if (result.outbound) {
    tab.outbound = tab.activeJob = result.id;
    appendMac(tab, "Queued · Ctrl-C stops this operation.");
  } else if (result.id) recordMacJob(tab.id, result.id);
  if (tab.task !== task) return;
  if (result.pending) {
    appendMac(tab, "Type y or yes to proceed, or press Enter to cancel.");
    return;
  }
  clearMacTask(tab);
  if (result.cancelled) appendMac(tab, task.outbound ? "Operation cancelled." : "Copy cancelled.");
}
async function runCommand({ command }) {
  const tab = activeTab();
  if (!tabReady(tab) || tab.kind !== "mac" || tab.sendingCommand || tab.activeJob || tab.task && !tab.task.approval) return;
  const task = tab.task, answer = command.trim().toLowerCase();
  tab.draft = "";
  tab.historyIndex = null;
  tab.scrollBottom = true;
  tab.sendingCommand = true;
  renderTerminal();
  try {
    if (tab.authorize) {
      await authorizeMacTab(tab, answer);
    } else if (task?.approval) {
      await confirmMac(tab, task, answer);
    } else if (command.trim()) {
      tab.localHistory.push(command);
      if (tab.localHistory.length > 200) tab.localHistory.shift();
      appendMac(tab, "Mac ADB > " + command);
      if (command.trim() === "help") appendMac(tab, MAC_HELP);
      else if (command.trim() === "exit") await closeTerminalTab(tab);
      else await reviewMac(tab, command);
    }
  } catch (error) {
    if (task && tab.task === task) clearMacTask(tab);
    if (tabReady(tab)) appendMac(tab, "Error · " + error.message + "\nType help for usage.");
  } finally {
    tab.sendingCommand = false;
    renderTerminal();
  }
}
async function reviewMac(tab, command) {
  const task = tab.task = { id: crypto.randomUUID() };
  appendMac(tab, "Checking file…");
  renderTerminal();
  try {
    const response = await api("/api/mac-adb/command", { command, tab: tab.id, generation: tab.generation, request: task.id });
    if (!tabReady(tab) || tab.task !== task) {
      if (response.review) await api("/api/transfers/invalidate", { review: response.review, generation: tab.generation, tab: tab.id });
      return;
    }
    if (response.selection) {
      if (response.selection.join("\n").length > 100000) {
        await api("/api/transfers/invalidate", { review: response.review, generation: tab.generation, tab: tab.id });
        clearMacTask(tab);
        throw Error("Selection exceeds the transcript. Review it in Files or Tools.");
      }
      task.outbound = true;
      task.approval = response.review;
      appendMac(tab, [response.device.Model, ...response.labels, size(response.total), ...response.selection,
        response.action === "send" ? "Send without overwriting? [y/N]" : "Install new apps only? [y/N]"].join("\n"));
      task.timer = setTimeout(() => {
        if (tab.task !== task) return;
        clearMacTask(tab);
        appendMac(tab, "Review expired. Run the command again.");
        renderTerminal();
      }, response.expires_in * 1000);
      return;
    }
    const file = response.files?.[0];
    if (!file || response.scope.partial) {
      await api("/api/transfers/invalidate", { review: response.review, generation: tab.generation, tab: tab.id });
      const issue = response.scope.exclusions[0];
      appendMac(tab, (issue ? excludeLabel(issue.reason) + (issue.detail ? " · " + issue.detail : "") +
        (issue.path ? "\n" + issue.path : "") : "Couldn’t verify this file.") +
        "\nIn Files, open the folder and use the file’s exact path.");
      clearMacTask(tab);
      return;
    }
    task.approval = response.review;
    appendMac(tab, "Phone file  " + file.path + "\nSize        " + (file.size == null ? "Unknown" : size(file.size)) +
      "\nSave to     " + response.scope.destination + "/" + file.local_rel +
      "\nProceed with copy? [y/N]");
    task.timer = setTimeout(() => {
      if (tab.task !== task) return;
      clearMacTask(tab);
      appendMac(tab, "Approval expired. Run the pull again.");
      renderTerminal();
    }, response.expires_in * 1000);
  } catch (error) {
    if (tab.task !== task) return;
    clearMacTask(tab);
    throw error;
  }
}
function appendMac(tab, text) {
  tab.scrollback = (tab.scrollback + (tab.scrollback ? "\n" : "") + text).slice(-120000);
  updateSplitPreview(tab);
}
function recordMacJob(id, job) {
  const tab = tabs.get(id);
  if (tab) {
    tab.activeJob = job;
    tab.copyPhase = "queued";
    appendMac(tab, "Copy queued…");
    updateMacResults().then(renderTerminal).catch(error => {
      appendMac(tab, "Couldn’t read copy status · " + error.message);
      renderTerminal();
    });
  }
}
async function updateMacResults() {
  for (const tab of tabs.values()) {
    if (tab.outbound || !tab.activeJob || tab.readingResult) continue;
    const job = transfers.find(item => item.id === tab.activeJob);
    if (!job) continue;
    if (liveTransfer.has(job.state)) {
      if (job.state !== tab.copyPhase) appendMac(tab, transferTitle(job));
      tab.copyPhase = job.state;
      continue;
    }
    tab.readingResult = true;
    try {
      const result = await api("/api/transfers?id=" + encodeURIComponent(job.id) + "&section=files");
      const saved = result.rows.find(file => ["copied", "reused"].includes(file.result.status));
      if (saved) appendMac(tab, "Saved to " + job.scope.destination + "/" + saved.result.local_rel +
        "\n" + (saved.result.local_integrity === "verified" ? "Local SHA-256  " + saved.result.receipt.sha256 : "Local integrity unchecked") +
        "\n" + phoneComparison(saved.result.comparison) + "\nReceipt recorded in Transfers.");
      else appendMac(tab, transferTitle(job) + " · " + (latest(job).detail || result.rows[0]?.result?.detail || "See Transfers for details.") +
        "\nCheck the phone and destination before retrying.");
      tab.activeJob = null;
    } catch (error) {
      appendMac(tab, "Couldn’t read the saved outcome · " + error.message + "\nOpen Transfers for this attempt.");
      tab.activeJob = null;
    } finally {
      tab.readingResult = false;
    }
  }
}
async function newPhoneShell(_value, control) {
  if (!ready() || control.disabled) return;
  closeTerminalMenu(false);
  control.disabled = true;
  const bound = generation(), device = model(selectedDevice), serial = selectedDevice.serial;
  const identity = identityKey(selectedDevice.identity);
  try {
    const session = await api("/api/terminal/new", { generation: bound });
    const tab = tabs.get(session.id) || addTab(session.id, "phone", { device, serial, generation: bound, identity });
    tab.focusOnReady = true;
    selectTab(tab.id);
    await refreshShells();
  } finally { if (control.isConnected) control.disabled = false; }
}
function newMacTab() {
  if (!ready()) return;
  const tab = addTab(crypto.randomUUID(), "mac", {
    device: model(selectedDevice), serial: selectedDevice.serial, generation: generation(),
    identity: identityKey(selectedDevice.identity), state: "ready", authorize: true,
  });
  appendMac(tab, "Open Mac ADB for " + tab.device + "? [y/N]");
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
  if (!preview || preview.hidden || preview.dataset.tab !== tab.id || previewTimer) return;
  previewTimer = setTimeout(async () => {
    previewTimer = null;
    try {
      const output = await retainedText(tab);
      if (preview.dataset.tab === tab.id) setText(preview, output.slice(-24000));
    } catch (error) {
      if (preview.dataset.tab === tab.id) setText(preview, error.message);
    }
  }, 150);
}

let terminalMenu;
function placeTerminalMenu() {
  if (!terminalMenu) return;
  const menu = $("terminal-menu"), anchor = document.querySelector(`[data-key="${terminalMenu.anchor}"]`);
  if (!anchor?.getClientRects().length) { closeTerminalMenu(false); return; }
  const bounds = anchor.getBoundingClientRect();
  const below = innerHeight - bounds.bottom - 9, above = bounds.top - 9;
  const openBelow = below >= menu.scrollHeight + 4 || below >= above;
  menu.style.maxHeight = Math.max(40, (openBelow ? below : above) - 4) + "px";
  menu.style.left = Math.max(8, Math.min(innerWidth - menu.offsetWidth - 8, bounds.right - menu.offsetWidth)) + "px";
  menu.style.top = (openBelow ? bounds.bottom + 4 : bounds.top - menu.offsetHeight - 4) + "px";
}
function closeTerminalMenu(restore = true) {
  if (!terminalMenu) return;
  const { anchor } = terminalMenu;
  terminalMenu = null;
  $("terminal-menu").hidden = true;
  $("terminal-menu").innerHTML = "";
  if (terminalVisible()) renderTerminal();
  if (restore) focusKey(anchor);
}
function terminalMenuKey(event) {
  const buttons = [...$("terminal-menu").querySelectorAll("[role=menuitem]:not(:disabled)")];
  if (event.key === "Escape" || event.key === "Tab") {
    if (event.key === "Escape") event.preventDefault();
    closeTerminalMenu();
    return;
  }
  if (!buttons.length) return;
  const index = buttons.indexOf(document.activeElement);
  const next = ({ ArrowDown: (index + 1) % buttons.length, ArrowUp: (index + buttons.length - 1) % buttons.length,
    Home: 0, End: buttons.length - 1 })[event.key];
  if (next === undefined) return;
  event.preventDefault();
  buttons[next].focus();
}
const termItem = (label, action, glyph, { disabled = false, shortcut } = {}) =>
  button(label, action, { glyph, disabled, style: "menu-item", attrs: 'role="menuitem" tabindex="-1"' })
    .replace("</button>", (shortcut ? `<kbd>${shortcut}</kbd>` : "") + "</button>");
const termDivider = '<hr role="separator">';
function openTerminalMenu(anchor, content, label) {
  if (terminalMenu?.anchor === anchor) { closeTerminalMenu(); return; }
  terminalMenu = { anchor };
  const menu = $("terminal-menu");
  menu.innerHTML = content;
  menu.setAttribute("aria-label", label);
  menu.hidden = false;
  renderTerminal();
  placeTerminalMenu();
  (menu.querySelector("[role=menuitem]:not(:disabled)") || menu).focus();
}
function terminalOptions() {
  const tab = activeTab();
  if (!tab) return;
  const live = ["starting", "ready"].includes(tab.state), phone = tab.kind === "phone";
  const inProgress = phone ? tabReady(tab) : Boolean(tab.task || tab.activeJob || tab.authorize) && tabReady(tab);
  const controls = termItem("Interrupt", "interrupt-shell", "alert", { disabled: !inProgress, shortcut: "Ctrl+C" }) +
    (phone ? termItem("Search output", "search-terminal", "search") :
      termItem("Command help", "help-terminal", "help", { disabled: tab.authorize })) +
    termItem("Export output", "export-terminal", "download") +
    (phone ? termItem("Split view", "split-terminal", "layers", { disabled: tabs.size < 2 }) : "") +
    termDivider +
    (phone ? termItem("Clear recorded command history", "erase-history", "history") : "") +
    termItem(live ? phone ? "Close shell" : "Close tab" : "Remove tab", live ? "close-shell" : "remove-shell",
      "close", { disabled: !live && Boolean(tab.activeJob) });
  openTerminalMenu("term-options", controls, tab.label + " options");
}
function newTabMenu() {
  openTerminalMenu("new-shell", ready() ?
    termItem("Phone Shell", "phone-shell", "terminal") + termItem("Mac ADB", "mac-authorize", "mac") :
    '<p class="terminal-menu-note">Verify your phone in Basic first.</p>', "New terminal tab");
}
function renderTerminalInline(tab) {
  const content = $("terminal-inline"), inline = tab?.inline;
  content.hidden = !inline;
  if (inline?.kind === "search") {
    replace("terminal-inline", `<form data-form="terminal-search" class="terminal-inline-actions">
      <label><span>Find in output</span><input name="query" data-key="terminal-query" type="search" maxlength="256"
        autocomplete="off" value="${escape(inline.query || "")}" required></label>
      <button class="button secondary" type="submit">Find</button>
      ${iconButton("Close search", "end-terminal-inline", "close")}</form>
      ${inline.result !== undefined ? `<pre tabindex="0" aria-label="Search results">${escape(inline.result)}</pre>` : ""}`);
  } else if (inline?.kind === "confirm") {
    replace("terminal-inline", `<div class="terminal-inline-actions"><p>${escape(inline.label)}</p>
      ${button("Cancel", "end-terminal-inline")}${button(inline.actionLabel, "confirm-terminal-action")}</div>`);
  } else {
    replace("terminal-inline", inline?.message ? `<p role="status">${escape(inline.message)}</p>` : "");
  }
  const split = $("split-output");
  const other = tabs.get(tab?.split);
  split.hidden = !other;
  const otherId = other?.id || "";
  if (split.dataset.tab !== otherId) {
    split.dataset.tab = otherId;
    setText(split, "");
    if (other) updateSplitPreview(other);
  }
}
async function closeTerminalTab(tab) {
  if (tab.kind === "phone") {
    await api("/api/terminal/close", { id: tab.id });
    await refreshShells();
  } else {
    if (!tab.authorize) await api("/api/mac-adb/close", { tab: tab.id, generation: tab.generation });
    clearMacTask(tab);
    tab.authorize = false;
    tab.state = "closed";
    appendMac(tab, "Session closed. Scrollback retained.");
    renderTerminal();
  }
  if (tab.id === selectedTab) focusKey("shell-" + tab.id);
}
function terminalConfirmation(label, actionLabel, confirm) {
  const tab = activeTab();
  closeTerminalMenu(false);
  tab.inline = { kind: "confirm", label, actionLabel, confirm };
  renderTerminalInline(tab);
  focusKey("end-terminal-inline");
}
async function removeTerminalTab(tab) {
  const order = [...tabs.keys()], index = order.indexOf(tab.id);
  if (tab.kind === "phone") {
    if (["starting", "ready"].includes(tab.state)) await api("/api/terminal/close", { id: tab.id });
    await api("/api/terminal/remove", { id: tab.id });
  } else if (tabReady(tab) && !tab.authorize) {
    await api("/api/mac-adb/close", { tab: tab.id, generation: tab.generation });
  }
  if (tab.kind === "mac") clearMacTask(tab);
  tab.finishWrite?.();
  tab.term?.dispose();
  tab.mount?.remove();
  tabs.delete(tab.id);
  if (selectedTab === tab.id) selectedTab = order[index + 1] || order[index - 1] || "";
  renderTerminal();
}
// One confirmation for every tab, whichever tab is selected and whatever its state.
function confirmTabClose(id) {
  const tab = tabs.get(id);
  if (!tab) return;
  closeTerminalMenu(false);
  const live = tabReady(tab) || tab.state === "starting";
  const busy = live && tab.kind === "mac" && Boolean(tab.task || tab.activeJob);
  const others = tabs.size > 1 ? "Other tabs and their work keep running." : "You can open a new tab at any time.";
  const effect = !live ? (tab.state === "disconnected" ?
      "This tab belongs to an earlier connection and is read-only. Closing it removes its saved output." :
      "This tab is read-only. Closing it removes its saved output.") :
    tab.kind === "mac" ? (busy ? "The command or transfer started from this tab will be stopped." : "This ends the Mac ADB session and removes its output.") :
    "This ends the phone shell, stops anything running in it and removes its output.";
  showModal("Close " + tab.label + "?", "", `<p class="confirm-copy">${escape(effect)} ${escape(others)}</p>
    <div class="dialog-actions">${button("Cancel", "close-dialog", { style: "text", key: "cancel-dialog" })}
    ${button("Close Tab", "tab-close-confirm", { style: "primary", value: tab.id })}</div>`, "confirm");
  focusKey("cancel-dialog");
}
const terminalActions = {
  "terminal-toggle": () => { drawer = !drawer; render(); if (drawer) focusPrompt(); },
  "hide-terminal": () => { drawer = false; render(); focusKey("terminal-toggle"); },
  "new-tab": newTabMenu,
  "phone-shell": newPhoneShell,
  "mac-authorize": () => { closeTerminalMenu(false); newMacTab(); },
  "shell-tab": selectTab,
  "tab-close": confirmTabClose,
  "tab-close-confirm": async id => {
    const tab = tabs.get(id), selected = selectedTab === id;
    dismissModal(false);
    if (tab) await removeTerminalTab(tab);
    if (selected && selectedTab) focusPrompt();
    else if (!focusKey("shell-" + selectedTab)) focusKey("new-shell");
  },
  "terminal-options": terminalOptions,
  "interrupt-shell": async () => {
    const tab = activeTab();
    closeTerminalMenu(false);
    focusPrompt();
    try { await interruptTab(tab); }
    catch (error) {
      if (tab.kind === "phone") throw error;
      appendMac(tab, "Error · " + error.message);
      renderTerminal();
    }
  },
  "close-shell": () => {
    const tab = activeTab();
    terminalConfirmation(tab.activeJob || tab.task ? "Close this tab and stop its current request?" : "End this session?",
      tab.kind === "mac" ? "Close tab" : "Close shell", closeTerminalTab);
  },
  "remove-shell": () => terminalConfirmation("Remove this tab and its retained output?", "Remove tab", async tab => {
    if (tab.kind === "phone") await api("/api/terminal/remove", { id: tab.id });
    tab.finishWrite?.();
    tab.term?.dispose();
    tab.mount?.remove();
    tabs.delete(tab.id);
    selectTab(tabs.keys().next().value || "");
  }),
  "help-terminal": () => {
    closeTerminalMenu(false);
    const tab = activeTab();
    appendMac(tab, MAC_HELP);
    tab.scrollBottom = true;
    renderTerminal();
    focusPrompt();
  },
  "search-terminal": () => {
    closeTerminalMenu(false);
    const tab = activeTab();
    tab.inline = { kind: "search" };
    renderTerminalInline(tab);
    focusKey("terminal-query");
  },
  "end-terminal-inline": () => { activeTab().inline = null; renderTerminal(); focusPrompt(); },
  "confirm-terminal-action": async () => {
    const tab = activeTab(), confirm = tab.inline?.confirm;
    if (!confirm) return;
    tab.inline = null;
    renderTerminal();
    try {
      await confirm(tab);
    } catch (error) {
      tab.inline = { message: error.message };
      renderTerminal();
    }
  },
  "erase-history": () => terminalConfirmation("Clear the app’s recorded input history? Android’s own shell history stays on the phone.",
    "Clear history", async tab => {
      await api("/api/terminal/clear_history", { id: tab.id });
      tab.inline = { message: "Recorded input history cleared." };
      renderTerminal();
      if (tab.id === selectedTab) focusPrompt();
    }),
  "export-terminal": async () => {
    const tab = activeTab();
    closeTerminalMenu();
    download(tab.label + ".txt", await retainedText(tab));
  },
  "split-terminal": () => {
    const tab = activeTab(), other = [...tabs.values()].find(item => item !== tab);
    closeTerminalMenu();
    tab.split = tab.split ? null : other?.id;
    renderTerminal();
    if (tab.split) $("split-output").focus();
  },
};
const terminalForms = {
  "terminal-command": runCommand,
  "terminal-search": async ({ query }) => {
    const tab = activeTab(), inline = tab.inline;
    const matches = (await retainedText(tab)).split("\n").filter(line => line.toLowerCase().includes(query.toLowerCase()));
    if (tab.inline !== inline || tab !== activeTab()) return;
    inline.query = query;
    inline.result = matches.slice(0, 200).join("\n") || "No matches";
    if (matches.length > 200) inline.result += "\nShowing the first 200 matches.";
    renderTerminalInline(tab);
  },
};
document.addEventListener("keydown", event => {
  const tab = event.target.closest('#term-tabs [role="tab"]');
  if (tab && ["Delete", "Backspace"].includes(event.key)) {
    event.preventDefault();
    return confirmTabClose(tab.dataset.value);
  }
  if (!tab || !["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
  const buttons = [...$("term-tabs").querySelectorAll('[role="tab"]')];
  const index = buttons.indexOf(tab);
  const next = ({ Home: 0, End: buttons.length - 1, ArrowLeft: (index + buttons.length - 1) % buttons.length,
    ArrowRight: (index + 1) % buttons.length })[event.key];
  event.preventDefault();
  selectTab(buttons[next].dataset.value, false);
  focusKey(buttons[next].dataset.key);
});

refreshShells();
setInterval(refreshShells, 1400);
