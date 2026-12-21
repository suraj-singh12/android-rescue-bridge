// Selection stays in the dialog. The server owns the immutable review.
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
const flowSteps = index => `<ol class="flow-steps" aria-label="Progress">${["Choose", "Review", "Send", "Verify"].map((name, i) =>
  `<li${i === index ? ' aria-current="step"' : ""} class="${i < index ? "done" : ""}">${name}</li>`).join("")}</ol>`;

function outboundForm(action) {
  const send = action === "send", title = send ? "Send to phone" : "Install apps";
  if (!ready()) return panel(title, "", "outbound", notice("No verified phone", "Connect and select your phone first."));
  if (outboundDraft?.action !== action || outboundDraft.generation !== generation()) {
    outboundDraft = { action, generation: generation(), picks: outboundDraft?.action === action ? outboundDraft.picks : [],
      phone: route === "browse" && draft().path || "/sdcard/Download", split: false };
  }
  panel(title, send ? "Choose files and folders on this Mac. Nothing on the phone is replaced." :
    "Choose trusted APK files. Existing apps won’t be replaced. Android may ask for approval.", "outbound",
    `<form data-form="outbound">${send ? flowSteps(0) : ""}<div id="outbound-picks"></div>
      <p class="form-error" id="form-error" role="alert" hidden></p>
      <div class="dialog-actions">${button("Cancel", "close-dialog", { style: "text", key: "cancel-dialog" })}
      <button type="submit" class="button primary" data-key="dialog-submit">${send ? "Review" : "Review installation"}</button></div></form>`);
  renderPicks();
}

function renderPicks() {
  const state = outboundDraft, send = state.action === "send", native = connection.finder;
  const rows = state.picks.map((pick, index) => `<li class="pick-row">${pick.kind === "path" ? "<span></span>" : entryIcon(pick.kind === "folder" ? "folder" : "file", pick.kind === "folder" ? "folder-icon" : "")}
    <div><strong>${escape(basename(pick.path))}</strong><small>${escape(parent(pick.path))}</small></div>
    ${iconButton("Remove " + basename(pick.path), "pick-remove", "close", { value: index, key: "pick-remove-" + pick.path })}</li>`).join("");
  current.delete("outbound-picks");
  replace("outbound-picks", `<section class="pick-section" aria-label="Selected on this Mac">
      <div class="pick-heading"><h3>${send ? "From this Mac" : "APK files"}</h3>
        ${native ? actions(button(send ? "Add files…" : "Add APK files…", "local-picker", { value: "file", glyph: "file", key: "add-files" }),
          send ? button("Add folder…", "local-picker", { value: "folder", glyph: "folder", key: "add-folder" }) : "") : ""}</div>
      ${rows ? `<ul class="pick-list">${rows}</ul><p class="dialog-note">${itemText(state.picks.length)} selected${send ? " · folders keep their names and contents" : ""}</p>` :
        `<p class="pick-empty">${native ? (send ? "Add files or a folder to begin." : "Add one or more APK files to begin.") :
          "Paste the full path of each file" + (send ? " or folder" : "") + " below."}</p>`}
      <details class="pick-manual" data-keep-open="manual-paths"${native ? "" : " open"}>
        <summary>${native ? "Enter paths instead" : "Mac paths"}</summary>
        <label class="form-field"><span>One absolute path per line</span>
          <textarea id="local-paths" rows="3" spellcheck="false" autocapitalize="off" placeholder="/Users/…" data-key="local-paths"></textarea></label>
        ${actions(button("Add paths", "pick-paths", { key: "add-paths" }))}</details></section>
    ${send ? `<section class="pick-section"><div class="pick-heading"><h3>To the phone</h3>
        ${button("Browse…", "phone-folders", { value: "/sdcard", key: "browse-phone" })}</div>
        <label class="form-field"><span>Phone folder</span><input name="phone" data-key="form-phone" value="${escape(state.phone)}"
          autocomplete="off" autocapitalize="off" spellcheck="false" required></label>
        <div id="phone-folders" class="folder-choices" aria-live="polite"></div></section>` :
      `<label class="ack"><input type="checkbox" name="split" data-key="split"${state.split ? " checked" : ""}><span>Install together as one base and split APK set</span></label>`}`);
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
  if (!formNode || !outboundDraft) return;
  if (formNode.elements.phone) outboundDraft.phone = formNode.elements.phone.value;
  if (formNode.elements.split) outboundDraft.split = formNode.elements.split.checked;
}

function outboundReview(review) {
  const send = review.action === "send", retry = (review.attempt || 1) > 1;
  const relative = name => send && name.startsWith(review.phone + "/") ? name.slice(review.phone.length + 1) : name;
  const files = review.items.filter(item => !item.directory).length, folders = review.items.length - files;
  const contents = send ? [countText(files), folders ? `${folders} empty ${folders === 1 ? "folder" : "folders"}` : "", size(review.total)].filter(Boolean).join(" · ") :
    countText(review.items.length) + " · " + size(review.total);
  const rows = review.items.map(item => `<li title="${escape(item.source)}">${entryIcon(item.directory ? "folder" : "file", item.directory ? "folder-icon" : "")}
    <div><strong>${escape(relative(item.name))}</strong>${item.check ? "<small>Checked on the phone first · sent only if it isn’t already there</small>" :
      send ? "" : `<small>${escape(basename(item.source))}</small>`}</div>
    <span>${item.directory ? "Empty folder" : size(item.size)}</span></li>`).join("");
  panel(retry ? "Review retry" : send ? "Review send" : "Review installation", send ?
    (retry ? "Only the items that weren’t confirmed are listed." : "Check the list and the phone folder, then send.") :
    "Install only apps you trust. No replacement or automatic permission grants.", "advanced-review",
    form("advanced-start", `<input type="hidden" name="review" value="${escape(review.review)}">
      ${send ? flowSteps(1) : ""}
      ${information({ Phone: review.device.Model, ...(send ? { "Phone folder": review.phone } : { Apps: review.labels.join(", ") }),
        [retry ? "Remaining" : "Selection"]: contents })}
      ${retry && review.kept ? notice(`${itemText(review.kept)} already confirmed`, "They stay on the phone and won’t be sent again.") : ""}
      ${review.skipped?.length ? notice(`${itemText(review.skipped.length)} left out`,
        "Changed or missing on this Mac since the first review. Start a new send for " + (review.skipped.length === 1 ? "it." : "them."), "warning") : ""}
      <section class="reviewed-scope"><h3>${send ? "Will be sent" : "Selected APKs"}</h3><ul class="review-list">${rows}</ul></section>
      ${send ? '<p class="dialog-note">Nothing on the phone is replaced. A name that’s already in use is reported as a conflict.</p>' : ""}`,
    send ? (retry ? "Send remaining" : "Send to phone") : "Install apps"));
}

const outboundActions = {
  send: () => outboundForm("send"),
  install: () => outboundForm("install"),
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
  "phone-folders": async path => {
    const list = $("phone-folders"), field = $("dialog").querySelector('[name="phone"]');
    const result = await api("/api/storage/folder?" + new URLSearchParams({ path, generation: outboundDraft.generation }));
    if (!list.isConnected) return;
    field.value = outboundDraft.phone = result.path;
    list.innerHTML = button("Phone storage", "phone-folders", { value: "/sdcard", style: "text" }) +
      result.entries.filter(row => row.kind === "D" && row.name !== "Android").map(row =>
        button(row.name, "phone-folders", { value: row.path, glyph: "folder", style: "text" })).join("");
    list.firstElementChild.focus();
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
    const review = await api("/api/outbound/review", { action: state.action, generation: state.generation,
      paths: state.picks.map(pick => pick.path), ...(state.action === "send" ? { phone: state.phone } : { split: state.split }) });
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
