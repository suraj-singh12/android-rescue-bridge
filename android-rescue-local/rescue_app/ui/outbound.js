let sends = [], outboundDraft = null;
const outboundKinds = new Set(["send", "install"]);
const dismissedOutcomes = new Set((() => {
  try { return JSON.parse(sessionStorage.getItem("dismissed-outcomes") || "[]"); } catch { return []; }
})());
function dismissOutcome(key) {
  dismissedOutcomes.add(key);
  try { sessionStorage.setItem("dismissed-outcomes", JSON.stringify([...dismissedOutcomes].slice(-200))); } catch { /* private window */ }
}
const itemText = count => `${count} ${count === 1 ? "item" : "items"}`;
const lostConnection = op => op.state === "interrupted" && (op.result?.reason === "connection-lost" || /connection lost/i.test(op.error || ""));
const unconfirmed = op => (op.result?.items || []).some(row => ["uncertain", "interrupted"].includes(row.status));
const sendTitle = op => {
  const send = op.kind === "send";
  return ({
    queued: send ? "Send queued" : "Installation queued", preparing: send ? "Preparing to send…" : "Preparing to install…",
    running: send ? "Sending to phone…" : "Installing apps…", completed: send ? "Sent to phone" : "Apps installed",
    interrupted: lostConnection(op) ? "Interrupted — phone disconnected" : send ? "Send interrupted" : "Installation interrupted",
    partial: send ? "Send finished with issues" : "Installation finished with issues",
    failed: op.result?.confirmed ? "Finished with issues" : unconfirmed(op) ? (send ? "Send not confirmed" : "Installation not confirmed") : send ? "Nothing was sent" : "Nothing was installed",
    cancelled: send ? "Send cancelled" : "Installation cancelled",
  })[op.state] || op.description;
};
const sendCount = op => {
  const result = op.result || {}, total = result.item_count ?? result.items?.length ?? result.total_categories ?? 0;
  if (!total) return "";
  if (activeStates.has(op.state)) return `${result.confirmed ?? 0} of ${total} done`;
  return `${result.confirmed ?? 0} of ${total} ${op.kind === "send" ? "confirmed" : "installed"}`;
};
// Install apps keeps its dialog. Sending files lives in the Share workspace (share.js).
function outboundForm() {
  const title = "Install apps";
  if (!ready()) return panel(title, "", "outbound", notice("No verified phone", "Connect and select your phone first."));
  if (outboundDraft?.generation !== generation()) outboundDraft = { generation: generation(), picks: outboundDraft?.picks || [], split: false };
  panel(title, "Choose trusted APK files. Existing apps won’t be replaced. Android may ask for approval.", "outbound",
    `<form data-form="outbound"><div id="outbound-picks"></div>
      <p class="form-error" id="form-error" role="alert" hidden></p>
      <div class="dialog-actions">${button("Cancel", "close-dialog", { style: "text", key: "cancel-dialog" })}
      <button type="submit" class="button primary" data-key="dialog-submit">Review installation</button></div></form>`);
  renderPicks();
}

function renderPicks() {
  const state = outboundDraft, native = connection.finder;
  const rows = state.picks.map((pick, index) => `<li class="pick-row">${pick.kind === "path" ? "<span></span>" : entryIcon("file")}
    <div><strong>${escape(basename(pick.path))}</strong><small>${escape(parent(pick.path))}</small></div>
    ${iconButton("Remove " + basename(pick.path), "pick-remove", "close", { value: index, key: "pick-remove-" + pick.path })}</li>`).join("");
  current.delete("outbound-picks");
  replace("outbound-picks", `<section class="pick-section" aria-label="Selected on this Mac">
      <div class="pick-heading"><h3>APK files</h3>
        ${native ? actions(button("Add APK files…", "local-picker", { value: "file", glyph: "file", key: "add-files" })) : ""}</div>
      ${rows ? `<ul class="pick-list">${rows}</ul><p class="dialog-note">${itemText(state.picks.length)} selected</p>` :
        `<p class="pick-empty">${native ? "Add one or more APK files to begin." : "Paste the full path of each file below."}</p>`}
      <details class="pick-manual" data-keep-open="manual-paths"${native ? "" : " open"}>
        <summary>${native ? "Enter paths instead" : "Mac paths"}</summary>
        <label class="form-field"><span>One absolute path per line</span>
          <textarea id="local-paths" rows="3" spellcheck="false" autocapitalize="off" placeholder="/Users/…" data-key="local-paths"></textarea></label>
        ${actions(button("Add paths", "pick-paths", { key: "add-paths" }))}</details></section>
    <label class="ack"><input type="checkbox" name="split" data-key="split"${state.split ? " checked" : ""}><span>Install together as one base and split APK set</span></label>`);
  const submitter = $("dialog").querySelector('button[type="submit"]');
  if (submitter) submitter.disabled = !state.picks.length;
}

function addPicks(paths, kind) {
  const known = new Set(outboundDraft.picks.map(pick => pick.path));
  for (const raw of paths) {
    const path = raw.trim().replace(/(.)\/+$/, "$1");
    if (path && !known.has(path)) { known.add(path); outboundDraft.picks.push({ path, kind }); }
  }
}
function keepOutboundFields() {
  const formNode = $("dialog").querySelector('[data-form="outbound"]');
  if (formNode?.elements.split && outboundDraft) outboundDraft.split = formNode.elements.split.checked;
}

function outboundReview(review) {
  const retry = (review.attempt || 1) > 1;
  const rows = review.items.map(item => `<li title="${escape(item.source)}">${entryIcon("file")}
    <div><strong>${escape(item.name)}</strong><small>${escape(basename(item.source))}</small></div><span>${size(item.size)}</span></li>`).join("");
  panel(retry ? "Review retry" : "Review installation", "Install only apps you trust. No replacement or automatic permission grants.", "advanced-review",
    form("advanced-start", `<input type="hidden" name="review" value="${escape(review.review)}">
      ${information({ Phone: review.device.Model, Apps: review.labels.join(", "),
        [retry ? "Remaining" : "Selection"]: countText(review.items.length) + " · " + size(review.total) })}
      ${retry && review.kept ? notice(`${itemText(review.kept)} already confirmed`, "They stay on the phone and won’t be installed again.") : ""}
      ${review.skipped?.length ? notice(`${itemText(review.skipped.length)} left out`,
        "Changed or missing on this Mac since the first review. Start a new installation for " + (review.skipped.length === 1 ? "it." : "them."), "warning") : ""}
      <section class="reviewed-scope"><h3>Selected APKs</h3><ul class="review-list">${rows}</ul></section>`, "Install apps"));
}

const outboundActions = {
  install: outboundForm,
  "local-picker": async kind => {
    keepOutboundFields();
    const { paths } = await api("/api/outbound/choose", { kind });
    if (modal !== "outbound") return;
    addPicks(paths, kind);
    renderPicks();
    focusKey(kind === "folder" ? "add-folder" : "add-files");
  },
  "pick-paths": () => {
    keepOutboundFields();
    const field = $("local-paths");
    const lines = field.value.split("\n").map(line => line.trim()).filter(Boolean);
    const invalid = lines.find(line => !line.startsWith("/"));
    if (invalid) throw new Error("Use full paths that start with /");
    if (!lines.length) throw new Error("Enter at least one path");
    $("form-error").hidden = true;
    addPicks(lines, "path");
    field.value = "";
    renderPicks();
    focusKey("local-paths");
  },
  "pick-remove": index => {
    keepOutboundFields();
    outboundDraft.picks.splice(Number(index), 1);
    renderPicks();
    const next = $("dialog").querySelectorAll('[data-act="pick-remove"]')[Math.min(Number(index), outboundDraft.picks.length - 1)];
    if (next) next.focus(); else focusKey(connection.finder ? "add-files" : "local-paths");
  },
  "sent-folder": path => {
    dismissModal();
    navigate("browse");
    return loadFolder(path);
  },
  "dismiss-strip": key => {
    dismissOutcome(key);
    replace("active-copy", activeStrip());
    focusKey("nav-" + route) || $("content").querySelector("h1")?.focus();
  },
};

async function reviewOutbound() {
  keepOutboundFields();
  const state = outboundDraft, field = $("local-paths");
  if (field?.value.trim()) outboundActions["pick-paths"]();
  const submitter = $("dialog").querySelector('button[type="submit"]');
  const title = submitter.textContent;
  submitter.textContent = "Checking files…";
  try {
    const review = await api("/api/outbound/review", { action: "install", generation: state.generation,
      paths: state.picks.map(pick => pick.path), split: state.split });
    if (modal === "outbound" && outboundDraft === state) outboundReview(review);
  } finally { submitter.textContent = title; }
}

async function updateOutboundTabs() {
  for (const tab of tabs.values()) {
    if (!tab.outbound || tab.readingResult) continue;
    tab.readingResult = true;
    try {
      const { operations: [op] } = await api("/api/operations?id=" + tab.outbound);
      if (!op) continue;
      const message = [op.description, readableState(op.state), op.result?.completed_categories != null ?
        op.result.completed_categories + "/" + op.result.total_categories : "", op.error].filter(Boolean).join(" · ");
      if (tab.lastStatus !== message) appendMac(tab, message);
      tab.lastStatus = message;
      if (!activeStates.has(op.state)) {
        for (const item of op.result?.items || []) appendMac(tab, item.label + " · " + item.detail);
        tab.outbound = tab.activeJob = tab.lastStatus = "";
      }
      renderTerminal();
    } finally { tab.readingResult = false; }
  }
}
