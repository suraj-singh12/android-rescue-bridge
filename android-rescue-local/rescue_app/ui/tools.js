function download(name, content) {
  const url = URL.createObjectURL(new Blob([content], { type: "text/plain;charset=utf-8" }));
  const anchor = document.createElement("a");
  anchor.href = url; anchor.download = name; anchor.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
const advanced = {
  apks: ["App installers", "Save base and split APKs for the apps you choose.", "layers", "Export installers"],
  appdata: ["App data", "Save private files only when Android grants run-as access to the app.", "folder", "Export app data"],
  providers: ["Android exports", "Choose which Android data providers to query.", "folder", "Export selected categories"],
  metadata: ["Device information", "Review the information reported by the verified phone.", "phone", "Save device report"],
  bugreport: ["Android bug report", "Collect a diagnostic ZIP from Android.", "file", "Collect bug report"],
  hash: ["Verification report", "Compare saved files with a case’s recorded SHA-256 values.", "check", "Verify saved files"],
  auto: ["Comprehensive acquisition", "Choose entire acquisition categories and review the scope.", "layers", "Start acquisition"],
  scrcpy: ["Screen control", "Open the verified phone in the optional scrcpy app.", "mac", "Launch screen control"],
};
const providerChoices = {
  call_log: "Call history", sms: "SMS messages", mms: "MMS messages",
  contacts_phones: "Contact phone numbers", calendar_events: "Calendar events",
};
const acquisitionChoices = {
  storage: "Shared storage", apks: "App installers", appdata: "App data",
  providers: "Android exports", metadata: "Device information", bugreport: "Android bug report", hash: "Local SHA-256 manifest",
};
const activityStates = {
  preparing: "Starting", queued: "Queued", running: "Active", paused: "Paused", verifying: "Verifying",
  completed: "Completed", partial: "Partially completed", unavailable: "Unavailable",
  failed: "Failed", cancelled: "Cancelled", interrupted: "Interrupted", ended: "Ended",
  exported: "Saved", empty: "Empty", restricted: "Android restricted", accessible: "Accessible",
  changed: "Changed", missing: "Missing", unreadable: "Unreadable", matched: "Matched",
  complete: "Completed", complete_with_errors: "Partially completed", selective_complete_with_open_items: "Partially completed",
};
const activeStates = new Set(["queued", "preparing", "running", "paused", "verifying", "retrying"]);
const retryableStates = new Set(["partial", "unavailable", "failed", "cancelled", "interrupted"]);

const finderNotice = () => connection.finder ? "" : '<p class="dialog-note">Finder actions are available on macOS.</p>';
const toolsError = () => '<p id="form-error" class="form-error" role="alert" hidden></p>';
const panelTrail = [];
function panel(title, description, kind, body, footer = "") {
  const dlg = $("dialog");
  const started = modal === "advanced-review" && kind === "activity-result";
  const loading = modal === "advanced-loading" || (kind === "advanced-loading" && modal === "advanced-flow");
  if (!dlg.open || kind === "tools" || started || (kind === "activity" && modal === "activity-result")) {
    panelTrail.length = 0;
  } else if (modal !== kind && !loading) {
    const secret = dlg.querySelector('input[type="password"]');
    if (secret) secret.value = "";
    const submitter = dlg.querySelector('button[type="submit"]:disabled');
    if (submitter && kind === "advanced-review") submitter.disabled = false;
    panelTrail.push({ title: $("dialog-title").textContent, kind: modal, width: dlg.className,
      nodes: [...dlg.children], focus: kind === "advanced-review" && submitter || document.activeElement,
      top: dlg.querySelector(".dialog-body").scrollTop });
  }
  const parent = panelTrail.at(-1);
  const back = parent ? button(kind === "advanced-review" && ["advanced-flow", "outbound"].includes(parent.kind) ?
    "Edit selection" : parent.title, "panel-back", { glyph: "chevron", style: "text panel-back" }) :
    kind === "activity" ? button("Tools", "tools", { glyph: "chevron", style: "text panel-back" }) :
    kind === "activity-result" ? button("Activity", "operations", { glyph: "chevron", style: "text panel-back" }) : "";
  const inventory = kind === "advanced-flow" && ["apks", "appdata"].includes(advancedDraft?.id);
  const wide = inventory || ["case-report", "diagnostics"].includes(kind);
  showModal(title, description, `<div class="tools-panel">${body}</div>`, kind, wide, footer, back);
  dlg.classList.add("tools-dialog");
}

function previousPanel() {
  const parent = panelTrail.pop();
  if (!parent) return;
  advancedNonce++;
  const dlg = $("dialog");
  dlg.replaceChildren(...parent.nodes);
  modal = dlg.dataset.kind = parent.kind;
  dlg.className = parent.width;
  dlg.querySelector(".dialog-body").scrollTop = parent.top;
  const target = parent.focus;
  if (dlg.contains(target) && !target.disabled) target.focus({ preventScroll: true });
  else $("dialog-title").focus();
  if (modal === "activity") {
    openActivity = "";
    activityRevision++;
    current.delete("activity-content");
    refreshActivity();
  }
}

const readableState = state => activityStates[state] || state.replaceAll("_", " ");
const statePill = state => pill(readableState(state), ["failed", "partial", "restricted", "changed", "missing", "interrupted"].includes(state) ? "amber" :
  ["completed", "exported", "matched", "complete"].includes(state) ? "green" : "");
const caseLabel = item => basename(item.path) + (item.device ? " · " + item.device : "");
const information = values => `<dl class="tools-fields">${Object.entries(values).map(([label, value]) =>
  `<dt>${escape(label)}</dt><dd>${escape(value || "Unavailable")}</dd>`).join("")}</dl>`;
const checkedList = (rows, selected, name, details = {}) => `<div class="tool-choices">${Object.entries(rows).map(([id, label]) =>
  `<label class="tool-choice"><input type="checkbox" name="${name}" value="${escape(id)}"${selected.has(id) ? " checked" : ""}>
    <span><strong>${escape(label)}</strong>${details[id] ? `<small>${escape(details[id])}</small>` : ""}</span></label>`).join("")}</div>`;

let advancedDraft, advancedNonce = 0, openActivity = "", activityPolling = false, activityRevision = 0;
let caseRows = [], historyPath = "";

function toolMenu() {
  panel("Tools", "", "tools", `<div class="tools-menu">
    ${[["advanced", "Advanced acquisition", "layers"], ["operations", "Activity", "download"],
      ["install", "Install apps", "layers"],
      ["cases", "Rescue History", "history"], ["connection-help", "Connection help", "phone"],
      ["diagnostics", "Diagnostics", "file"], ["settings", "Settings", "tools"]]
      .map(([key, title, glyph]) => button(title, key, { glyph, tail: "chevron" })).join("")}</div>`);
}

function advancedMenu() {
  advancedNonce++;
  panel("Advanced acquisition", "Review the data and destination before starting.", "advanced",
    `<div class="tools-list">${Object.entries(advanced).map(([id, [label, detail, glyph]]) =>
      `<button class="tool-row" type="button" data-act="advanced-select" data-value="${id}" data-key="tool-${id}">
        ${entryIcon(glyph)}<span><strong>${label}</strong><small>${detail}</small></span>${icon("chevron")}</button>`).join("")}</div>`);
}

async function loadAdvanced(id) {
  if (!advanced[id]) return;
  const nonce = ++advancedNonce;
  const [title, description] = advanced[id];
  advancedDraft = { id, selected: new Set(), filter: "all", query: "", destination: connection.settings?.output_dir || "~/AndroidRescue" };
  if (id !== "hash" && !ready()) {
    panel(title, description, "advanced-flow", notice("Verify the phone first", "Connect and select your Android phone to use this tool.", "warning"),
      actions(button("Connection help", "connection-help")));
    return;
  }
  panel(title, description, "advanced-loading", '<p role="status">Loading…</p>');
  try {
    const data = id === "hash" ? await api("/api/cases") :
      await api("/api/advanced/inventory", { action: id, generation: generation() });
    if (nonce !== advancedNonce || modal !== "advanced-loading") return;
    advancedDraft.data = data;
    renderAdvanced();
  } catch (error) {
    if (nonce !== advancedNonce || modal !== "advanced-loading") return;
    panel(title, description, "advanced-flow", notice("Couldn’t load this workflow", error.message, "warning"),
      actions(button("Try again", "advanced-select", { value: id })));
  }
}

function visibleApps(draft) {
  const query = draft.query.toLocaleLowerCase();
  return draft.data.apps.filter(row => row.id.toLocaleLowerCase().includes(query) &&
    (draft.filter === "all" || (draft.filter === "third-party" ? row.third_party : !row.third_party)));
}

function renderApps() {
  const draft = advancedDraft;
  const rows = visibleApps(draft);
  const selectable = rows.filter(row => draft.id === "apks" || row.status === "accessible");
  const selected = selectable.filter(row => draft.selected.has(row.id)).length;
  replace("advanced-apps", rows.length ? `<ul class="tools-list">${rows.map(row => `<li class="tool-app">
    <label class="tool-choice"><input type="checkbox" data-app="${escape(row.id)}" data-key="app-${escape(row.id)}"
      ${draft.selected.has(row.id) ? "checked" : ""} ${draft.id === "appdata" && row.status !== "accessible" ? "disabled" : ""}>
      <span><strong>${escape(row.id)}</strong><small>${row.third_party ? "Third-party app" : "System app"}</small></span>
    </label>${row.status ? statePill(row.status) : ""}${row.detail && row.status !== "accessible" ?
      `<small class="tool-app-detail">${escape(row.detail)}</small>` : ""}</li>`).join("")}</ul>` : '<p class="dialog-note">No applications match this view.</p>');
  const selectAll = $("advanced-all");
  selectAll.disabled = !selectable.length;
  selectAll.checked = selectable.length > 0 && selected === selectable.length;
  selectAll.indeterminate = selected > 0 && selected < selectable.length;
  $("advanced-count").textContent = `${draft.selected.size} selected · ${rows.length} shown`;
  updateAdvancedReview();
}

function updateAdvancedReview() {
  const formNode = $("dialog").querySelector('form[data-form="advanced-review"]');
  if (!formNode) return;
  const id = advancedDraft.id;
  const blocked = ["apks", "appdata", "providers", "auto"].includes(id) && !advancedDraft.selected.size ||
    id === "hash" && !formNode.elements.case?.value;
  const review = formNode.querySelector('button[type="submit"]');
  if (review) review.disabled = blocked;
}

function renderAdvanced() {
  const draft = advancedDraft;
  const { id, data } = draft;
  const [title, description, , startLabel] = advanced[id];
  let body = "";
  if (id === "apks" || id === "appdata") {
    body = `<div class="tools-filters">
      <label class="form-field"><span>Search packages</span><input id="advanced-query" type="search" value="${escape(draft.query)}" autocomplete="off"></label>
      <label class="form-field"><span>Show</span><select id="advanced-filter">
        ${[["all", "All apps"], ["third-party", "Third-party apps"], ["system", "System apps"]]
          .map(([value, text]) => `<option value="${value}"${draft.filter === value ? " selected" : ""}>${text}</option>`).join("")}
      </select></label></div>
      <div class="tools-selection"><label class="ack"><input type="checkbox" id="advanced-all"><span>Select All shown</span></label>
      <p id="advanced-count" role="status"></p></div>
      <div id="advanced-apps" class="tools-inventory" tabindex="0" aria-label="Installed apps"></div>
      ${id === "appdata" && !data.apps.some(row => row.status === "accessible") ?
        notice("No accessible app data", "Android did not grant run-as access to any installed application.", "warning") : ""}`;
  } else if (id === "providers") {
    body = checkedList(providerChoices, draft.selected, "scope") +
      '<p class="dialog-note">Android permissions and available providers determine which categories can be saved.</p>';
  } else if (id === "hash") {
    body = data.cases.length ? `<label class="form-field"><span>Existing case</span><select name="case" required>
      <option value="">Choose a case</option>${data.cases.map(row =>
        `<option value="${escape(row.path)}"${draft.casePath === row.path ? " selected" : ""}>${escape(caseLabel(row))}</option>`).join("")}</select></label>
      ${notice("Local SHA-256 check", "Compare files with their saved manifests or receipts. This works without a phone. Any source comparisons shown are from the original copy.")}` :
      notice("No cases available", "Use Rescue History or Settings to select a previously saved case.");
  } else if (id === "auto") {
    body = checkedList(acquisitionChoices, draft.selected, "scope", {
      storage: data.roots.length ? data.roots.map(root => root.remote).join(" · ") :
        "No readable roots found. This category will report unavailable.",
      apks: `All ${data.apps.length} installed packages shown by Android, including system apps.`,
      appdata: "Check all installed apps and archive only those that permit run-as. Android may restrict every app.",
      providers: Object.values(providerChoices).join(", "),
      metadata: "Device, Android version, security patch and build information.",
      bugreport: "Android diagnostics can contain sensitive information.",
      hash: "Record local hashes for this new acquisition after collection.",
    });
  } else if (id === "metadata") {
    body = information(data.device);
  } else if (id === "bugreport") {
    body = notice("Contains sensitive diagnostics", "The report can include device identifiers, app and system logs, and recent activity. Keep the saved ZIP private.") +
      '<p class="dialog-note">Collection may take several minutes. You can check status or cancel in Activity.</p>';
  } else if (!data.available) {
    panel(title, description, "advanced-flow", notice("scrcpy is unavailable",
      "Install scrcpy with Homebrew (brew install scrcpy), then reopen this tool. The phone must be verified before a session can start.", "warning"),
      actions(button("Check again", "advanced-select", { value: id })));
    return;
  } else {
    body = notice("Interactive session", "Screen control opens a separate app. Your interactions can change the phone. Use Stop in Activity to end the session.");
  }
  const destination = ["hash", "scrcpy"].includes(id) ? "" : formField("Save new case in", "destination", draft.destination);
  const canAdvance = id !== "hash" || data.cases.length;
  const reviewLabel = ["metadata", "bugreport", "hash", "scrcpy"].includes(id) ? "Review " + startLabel.toLowerCase().replace(/^(save|collect|verify|launch) /, "") : "Review selection";
  panel(title, description, "advanced-flow",
    `<form data-form="advanced-review" class="tools-form">${data.device ? `<p class="dialog-note">Verified phone · ${escape(data.device.Model)}</p>` : ""}
      ${body}${destination}${toolsError()}<div class="tools-actions">
      ${canAdvance ? submit(reviewLabel) : ""}</div></form>`);
  current.delete("advanced-apps");
  if (id === "apks" || id === "appdata") renderApps();
  updateAdvancedReview();
}

function showAdvancedReview(review, retry = false) {
  if (review.selection) return outboundReview(review);
  const id = review.action;
  const [title, , , label] = advanced[id];
  panel(title, retry ? "Confirm the original scope for another attempt." : "Confirm this operation and its exact destination.",
    "advanced-review", form("advanced-start", `<input type="hidden" name="review" value="${escape(review.review)}">
    ${information({ Phone: review.device?.Model || "Local case", ...(review.destination ? { Destination: review.destination } : {}) })}
    <section class="reviewed-scope"><h3>Reviewed scope</h3><ul>${review.labels.map(value => `<li>${escape(value)}</li>`).join("")}</ul></section>
    ${retry && review.destination && id !== "hash" ? '<p class="dialog-note">A new case preserves the files and results from the previous attempt.</p>' : ""}
    ${id === "bugreport" || (id === "auto" && review.labels.includes("Android bug report")) ?
      notice("Sensitive diagnostic content", "Keep the report private and review it before sharing.") : ""}`, label));
}

function activityProgress(op) {
  if (!activeStates.has(op.state) || op.state === "queued") return "";
  const { percent, phase } = op.progress;
  const label = op.kind === "scrcpy" ? (op.state === "preparing" ? "Waiting for a video frame" : "Phone screen displayed") :
    phase || (op.kind === "bugreport" ? "Waiting for Android to finish the report" : "Working");
  if (op.kind === "scrcpy" && op.state === "running") return `<p class="dialog-note">${label}</p>`;
  const aggregate = ["auto", "send", "install"].includes(op.kind) && op.result?.total_categories ?
    `${op.result.completed_categories} of ${op.result.total_categories} items finished · ` : "";
  return `<div class="tools-progress"><span>${aggregate}${escape(label)}${Number.isFinite(percent) ? " · " + number.format(percent) + "%" : ""}</span>
    <progress aria-label="${escape(label)}"${Number.isFinite(percent) ? ` value="${percent}" max="100"` : ""}></progress></div>`;
}

const taskNames = { "Reviewed transfer": "Copy to Mac", "Mac ADB exact pull": "Mac ADB copy" };
const taskName = op => taskNames[op.description] || op.description;
const activityTime = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
// Older entries recorded only a process status. Say so instead of guessing a cause.
const legacyFailure = /^Process exited with status -?\d+$/;
const activityError = op => !op.error ? "" : legacyFailure.test(op.error) ?
  "Ended with an error. No cause was recorded for this older entry." : op.error;
function activityDevice(op) {
  const transfer = op.transfer && transfers.find(item => item.id === op.transfer);
  if (transfer) return transfer.scope.device.model;
  if (!op.device) return "";
  return op.device === op.device_serial ? "Phone " + op.device : op.device;
}
function activityRow(op) {
  const live = activeStates.has(op.state), outbound = outboundKinds.has(op.kind);
  const transfer = op.transfer && transfers.find(item => item.id === op.transfer);
  const count = op.kind === "hash" ? undefined : op.result?.artifact_count ?? transfer?.unique_saved;
  const scope = outbound ? "" : op.scope.length > 2 ? `${op.scope.slice(0, 2).join(", ")} and ${op.scope.length - 2} more` : op.scope.join(", ");
  const outcome = outbound ? sendCount(op) : count !== undefined ? countText(count) + " saved" : "";
  const subtitle = [activityDevice(op), scope, outcome].filter(Boolean).join(" · ");
  const where = op.destination || (outbound && op.phone) || "";
  const problem = outbound ? (lostConnection(op) ? "The phone disconnected" : "") : activityError(op);
  const when = op.ended_at || op.started_at || op.created_at;
  return `<article class="tools-entry"><div class="tools-entry-heading"><h3>${escape(taskName(op))}</h3>${statePill(op.state)}</div>
    ${subtitle ? `<p>${escape(subtitle)}</p>` : ""}
    ${where || when ? `<p class="entry-meta">${where ? `<span title="${escape(where)}">${icon(outbound ? "phone" : "folder")}${escape(outbound ? where : basename(where))}</span>` : ""}
      ${when ? `<time>${escape(activityTime.format(new Date(when * 1000)))}</time>` : ""}</p>` : ""}
    ${problem ? `<p class="entry-problem">${escape(problem)}</p>` : ""}${activityProgress(op)}
    ${actions(op.transfer ? button("View report", "report", { value: op.transfer, key: "transfer-" + op.id }) :
        button("View results", "activity-results", { value: op.id, key: "result-" + op.id }),
      !live && op.reviewed && (outbound ? op.retry === "ready" : retryableStates.has(op.state)) ?
        button(outbound ? "Retry remaining" : "Retry", "activity-retry", { value: op.id, key: "retry-" + op.id }) : "",
      connection.finder && op.result?.destination_identity ? button("Open in Finder", "activity-reveal", { value: op.id, key: "finder-" + op.id, style: "text" }) : "",
      live ? button(op.kind === "scrcpy" ? "Stop" : "Cancel", "activity-cancel", { value: op.id, key: "cancel-" + op.id, style: "text" }) : "")}</article>`;
}

function operationsView() {
  openActivity = "";
  activityRevision++;
  current.delete("activity-content");
  panel("Activity", "Follow live work and open its saved results.", "activity",
    '<div id="activity-content"><p role="status">Loading activity…</p></div>');
  return refreshActivity();
}

function showActivityResults(id) {
  openActivity = id;
  activityRevision++;
  current.delete("activity-content");
  panel("Results", "", "activity-result", '<div id="activity-content"><p role="status">Loading results…</p></div>');
  return refreshActivity();
}

function artifactRows(op, row) {
  const paths = [...(row.artifacts || []), ...(row.examples || [])];
  if (!paths.length) return "";
  const folders = new Set(paths.map(parent));
  const shared = folders.size === 1 && paths.length > 1 ? [...folders][0] : "";
  return `${shared ? `<p class="artifact-folder">${icon("folder")}<span>${escape(shared)}</span></p>` : ""}
    <ul class="artifact-list">${paths.map(path => `<li><code title="${escape(path)}">${escape(shared ? basename(path) : path)}</code>
      ${connection.finder && (row.artifacts || []).includes(path) ?
        button("Show in Finder", "activity-artifact", { value: JSON.stringify([op.id, path]), key: "artifact-" + path, style: "text" }) : "<span></span>"}</li>`).join("")}</ul>`;
}
// Tool output such as "adb: error: …" belongs under Details, not in the summary.
const rawDetail = row => /\badb: |\berror: |Traceback|\bEOF\b/.test(row.detail || "");
function resultRow(op, row) {
  return `<li class="tool-result"><div class="tools-entry-heading"><strong>${escape(row.label)}</strong>${statePill(row.status)}</div>
    ${row.detail ? `<p>${escape(rawDetail(row) ? "Android couldn’t provide this item. The device message is under Details." : row.detail)}</p>` : ""}${row.count !== undefined ? `<p>${escape(countText(row.count))}</p>` : ""}
    ${row.information ? information(row.information) : ""}${artifactRows(op, row)}</li>`;
}

const sentStates = { completed: ["Verified", "green"], running: ["Sending", ""], pending: ["Not sent", ""],
  uncertain: ["Not confirmed", "amber"], interrupted: ["Not confirmed", "amber"], failed: ["Failed", "amber"], conflict: ["Name in use", "amber"] };
function sentPill(op, row) {
  let [label, tone] = sentStates[row.status] || [readableState(row.status), ""];
  if (row.status === "completed") label = op.kind === "install" ? "Installed" : row.verification === "size" ? "Size checked" :
    row.verification === "folder" ? "Created" : "Verified";
  if (op.kind === "install" && row.status === "running") label = "Installing";
  if (op.kind === "install" && row.status === "pending") label = "Not installed";
  return pill(label, tone);
}
function sentRow(op, row) {
  const name = op.phone && row.label.startsWith(op.phone + "/") ? row.label.slice(op.phone.length + 1) : row.label;
  return `<li class="sent-row"><div><strong>${escape(name)}</strong>${row.detail ? `<small>${escape(row.detail)}</small>` : ""}</div>${sentPill(op, row)}</li>`;
}
function sentExplanation(op, rows, left) {
  const send = op.kind === "send";
  if (activeStates.has(op.state)) return "You can keep browsing or use Terminal while this runs.";
  const retry = !left ? "" : op.retry === "ready" ? ` Retry ${send ? "sends" : "installs"} only the ${itemText(left)} that ${left === 1 ? "isn’t" : "aren’t"} confirmed, after a fresh review.` :
    op.retry === "reconnect" ? ` Reconnect the same phone${op.device ? " (" + op.device + ")" : ""} to retry the remaining ${itemText(left)}.` : "";
  const kept = rows.some(row => row.status === "completed") ? " Confirmed items are safe on the phone." : "";
  if (op.state === "completed") return !send ? "Android confirmed each installation." :
    rows.some(row => row.verification === "size") ? "Everything arrived. This phone can’t report SHA-256, so some items were checked by size only." :
    "Everything arrived in the phone folder and was checked against the reviewed files.";
  if (lostConnection(op)) return "The phone disconnected, so nothing more was written." + kept + retry;
  if (op.state === "interrupted") return "This stopped before it finished." + kept + retry;
  if (op.state === "cancelled") return "You stopped this before it finished." + kept + retry;
  return (send ? "Nothing on the phone was replaced." : "Existing apps were not replaced.") + kept + retry;
}
function sentBody(op) {
  const result = op.result || {}, rows = result.items || [], live = activeStates.has(op.state), send = op.kind === "send";
  const done = rows.filter(row => row.status === "completed"), open = rows.filter(row => row.status !== "completed");
  const left = open.filter(row => !row.carried).length;
  const tally = [["uncertain", "not confirmed"], ["pending", "not sent"], ["failed", "failed"], ["conflict", "name in use"]].map(([status, label]) => {
    const total = open.filter(row => row.status === status || status === "uncertain" && row.status === "interrupted").length;
    return total ? `${total} ${label}` : "";
  }).filter(Boolean).join(" · ");
  const failure = !rows.length && !live ? op.error || result.detail : "";
  const technical = rows.filter(row => row.technical || row.source || row.sha256);
  const folded = rows.length > 12 && done.length > 4;
  return `<section class="outcome ${live ? "" : op.state === "completed" ? "good" : "attention"}">
      <div class="tools-entry-heading"><h3>${escape(sendTitle(op))}</h3>${statePill(op.state)}</div>
      ${rows.length ? `<p class="outcome-count"><strong>${done.length} of ${rows.length}</strong> ${send ? "confirmed on the phone" : "installed"}${tally && !live ? `<span> · ${tally}</span>` : ""}</p>` : ""}
      <p>${escape(sentExplanation(op, rows, left))}</p>
      ${failure ? notice(send ? "Couldn’t start sending" : "Couldn’t start installing", failure, "warning") : ""}</section>
    ${information({ Phone: op.device, ...(op.phone ? { "Phone folder": op.phone } : {}), ...((op.attempt || 1) > 1 ? { Attempt: String(op.attempt) } : {}) })}
    ${activityProgress(op)}
    ${rows.length ? `<ul class="sent-list">${(folded ? open : rows).map(row => sentRow(op, row)).join("")}</ul>` : ""}
    ${folded ? `<details class="sent-more" data-keep-open="confirmed-items"><summary>${itemText(done.length)} confirmed</summary>
      <ul class="sent-list">${done.map(row => sentRow(op, row)).join("")}</ul></details>` : ""}
    <div class="tools-actions">${actions(
      !live && op.retry === "ready" ? button(`Retry remaining ${itemText(left)}`, "activity-retry", { value: op.id, style: "primary" }) : "",
      !live && op.retry === "reconnect" ? button(`Retry remaining ${itemText(left)}`, "activity-retry", { value: op.id, disabled: true,
        attrs: 'title="Reconnect the same phone first"' }) : "",
      op.phone && op.retry !== "reconnect" && (ready() && op.connection_generation === generation() || op.retry === "ready") ?
        button("Open phone folder", "sent-folder", { value: op.phone }) : "",
      live ? button("Cancel", "activity-cancel", { value: op.id }) : "")}</div>
    <details data-keep-open="technical-output" class="tool-technical"><summary>Details</summary>
      ${technical.length ? `<ul class="technical-list">${technical.map(row => `<li><strong>${escape(row.label)}</strong>
        ${information({ ...(row.source ? { "Mac source": row.source } : {}), ...(row.size != null && row.source ? { Size: number.format(row.size) + " bytes" } : {}),
          ...(row.sha256 ? { "SHA-256": row.sha256 } : {}), ...(row.technical ? { Reported: row.technical } : {}) })}</li>`).join("")}</ul>` : ""}
      ${op.error ? `<p class="dialog-note">${escape(op.error)}</p>` : ""}
      <pre class="operation-output">${escape(op.output_tail || "No process output was recorded.")}</pre></details>`;
}

function resultBody(op) {
  if (outboundKinds.has(op.kind)) return sentBody(op);
  const result = op.result || {};
  const rows = result.items || [];
  const categories = [...new Set(rows.map(row => row.category))];
  const storageNote = op.kind === "hash" ? notice("Local verification", "Results compare the saved files with recorded hashes. Source comparisons refer to the original acquisition.") : "";
  const appDataRows = rows.filter(row => row.category === "appdata");
  const emptyData = (op.kind === "appdata" || appDataRows.length) && !activeStates.has(op.state) &&
    !appDataRows.some(row => row.artifacts.length) ?
    notice("No app data was recovered", "Review each selected app for its Android access or archive result.", "warning") : "";
  const status = activityError(op) || result.detail;
  const live = activeStates.has(op.state);
  const buttons = actions(
    connection.finder && result.destination_identity ? button("Open in Finder", "activity-reveal", { value: op.id, glyph: "folder" }) : "",
    op.kind === "hash" && rows.length ? button("Download verification report", "download-verification", { value: op.id }) : "",
    live ? button(op.kind === "scrcpy" ? "Stop" : "Cancel", "activity-cancel", { value: op.id }) : "");
  return `<div class="tools-entry-heading"><h3>${escape(taskName(op))}</h3>${statePill(op.state)}</div>
    ${information({ ...(activityDevice(op) ? { Phone: activityDevice(op) } : {}), ...(op.destination ? { Destination: op.destination } : {}),
      ...(result.artifact_count !== undefined && op.kind !== "hash" ? { "Saved files": String(result.artifact_count) } : {}) })}
    ${storageNote}${emptyData}
    ${status ? notice(live ? "Status" : "What happened", status, "warning") : ""}
    ${activityProgress(op)}
    ${categories.map(category => `<section class="tools-results">${op.kind === "auto" ?
      `<h3>${escape(acquisitionChoices[category])}</h3>` : ""}
      <ul class="tools-list">${rows.filter(row => row.category === category).map(row => resultRow(op, row)).join("")}</ul></section>`).join("")}
    ${!rows.length && !live && !op.error && op.kind !== "scrcpy" ? '<p class="dialog-note">No itemized results were recorded for this activity.</p>' : ""}
    ${buttons.includes("<button") ? `<div class="tools-actions">${buttons}</div>` : ""}
    <details data-keep-open="technical-output" class="tool-technical"><summary>Details</summary>
    ${op.error && op.error !== status ? `<p class="dialog-note">${escape(op.error)}</p>` : ""}
    ${rows.some(rawDetail) ? `<ul class="technical-list">${rows.filter(rawDetail).map(row => `<li><strong>${escape(row.label)}</strong>
      <code>${escape(row.detail)}</code></li>`).join("")}</ul>` : ""}
    <pre class="operation-output">${escape(op.output_tail || "No process output was recorded.")}</pre></details>`;
}

async function refreshActivity() {
  if (!["activity", "activity-result"].includes(modal) || activityPolling) return;
  activityPolling = true;
  const revision = activityRevision;
  const kind = modal;
  try {
    const { operations } = await api("/api/operations" + (openActivity ? "?" + new URLSearchParams({ id: openActivity }) : ""));
    if (activityRevision !== revision || modal !== kind) return;
    const body = kind === "activity-result" ?
      (operations[0] ? resultBody(operations[0]) : "<p>This activity is no longer available.</p>") :
      (operations.length ? operations.map(activityRow).join("") : '<p>No activity has been recorded yet.</p>');
    if (kind === "activity-result" && operations[0]) {
      const op = operations[0], rows = op.result?.items || [];
      $("dialog").classList.toggle("wide-dialog", !outboundKinds.has(op.kind) &&
        rows.some(row => (row.artifacts || []).length || (row.examples || []).length || row.information));
    }
    replace("activity-content", body);
  } catch (error) {
    if (activityRevision === revision && modal === kind) replace("activity-content", notice("Couldn’t load activity", error.message, "warning"));
  } finally { activityPolling = false; }
}

async function casesView() {
  const { cases } = await api("/api/cases");
  caseRows = cases;
  if (!cases.some(item => item.path === historyPath)) historyPath = connection.settings?.active_case || "";
  panel("Rescue History", "Select a case to inspect its saved reports or use it for future reviewed copies.", "cases",
    (cases.length ? `<label class="form-field"><span>Existing case</span><select id="history-case">
      <option value="">Choose a case</option>${cases.map(item =>
        `<option value="${escape(item.path)}"${historyPath === item.path ? " selected" : ""}>${escape(caseLabel(item))}</option>`).join("")}
      </select></label><div id="case-content"></div>` :
      '<p>No saved cases were found in the current output folder or Activity.</p>') + toolsError());
  current.delete("case-content");
  if (cases.length) renderCase();
}

function renderCase() {
  const item = caseRows.find(row => row.path === historyPath);
  replace("case-content", item ? `<article class="tools-entry">${statePill(item.status)}
      ${information({ Phone: item.device, Folder: item.path, Failures: String(item.failures), Pending: String(item.pending) })}
      ${actions(connection.finder ? button("Open in Finder", "open-case", { value: item.path }) : "",
        button("Use this case", "use-case", { value: item.path }),
        button("Verify saved files", "history-verify", { value: item.path }))}
      ${item.reports.length ? `<h3>Saved reports</h3><div class="tools-list">${item.reports.map(report => button(report.replace(/\.(json|csv|txt|md)$/, "").replaceAll("-", " "),
        "case-report", { value: report, key: "report-" + report, glyph: "file", tail: "chevron", style: "text" })).join("")}</div>` :
        '<p class="dialog-note">This case has no saved reports yet.</p>'}
      ${finderNotice()}</article>` : "");
}

function settingsView() {
  const settings = connection.settings || {};
  panel("Settings", "Set the default output and how many workers can run after relaunch.", "settings",
    form("settings", formField("Mac output folder", "output_dir", settings.output_dir || "~/AndroidRescue") +
      formField("Case name (optional)", "case_name", settings.case_name || "").replace(" required", "") +
      formField("Worker limit (1–12)", "max_workers", settings.max_workers || 3, "", "number") +
      formField("Existing case path (optional)", "active_case", settings.active_case || "").replace(" required", "") +
      (settings.active_case ? notice("Case selected for new copies", settings.active_case) : "") +
      actions(settings.active_case ? button("Use a new case", "new-case") : "",
        ready() ? button("Disconnect phone", "disconnect") : ""), "Save settings"));
}

const toolsActions = {
  tools: toolMenu, advanced: advancedMenu, "advanced-select": loadAdvanced,
  "panel-back": previousPanel, operations: operationsView, cases: casesView, settings: settingsView,
  "activity-results": showActivityResults,
  "activity-cancel": async id => { await api("/api/operation/cancel", { id }); await refreshActivity(); },
  "activity-retry": async id => {
    // The verified phone may have returned since the last connection poll. Ask for its current generation.
    const { operations: [op] } = await api("/api/operations?" + new URLSearchParams({ id }));
    if (op?.kind === "send") return shareActions["share-retry"](id);
    showAdvancedReview(await api("/api/advanced/retry", { id, generation: op?.retry_generation ?? generation() }), true);
  },
  "activity-reveal": id => api("/api/advanced/reveal", { id }),
  "activity-artifact": value => { const [id, path] = JSON.parse(value); return api("/api/advanced/reveal", { id, path }); },
  "download-verification": async id => {
    const { operations: [op] } = await api("/api/operations?" + new URLSearchParams({ id }));
    download("android-rescue-verification.txt", ["Android Rescue Local verification", op.destination,
      "Method: local SHA-256 comparison with recorded baselines.", ...op.result.items.flatMap(row =>
        [`${row.label} · ${readableState(row.status)} · ${row.count ?? ""} ${row.detail || ""}`, ...(row.examples || [])])].join("\n"));
  },
  "open-case": path => api("/api/open_case", { path }),
  "use-case": async path => {
    await api("/api/settings", { active_case: path }); cancelReview(); await tick(); announce("Case selected for future copies.");
  },
  "new-case": async () => { await api("/api/settings", { active_case: "" }); cancelReview(); await tick(); settingsView(); },
  "history-verify": async path => {
    await loadAdvanced("hash");
    if (modal === "advanced-flow" && advancedDraft?.id === "hash") { advancedDraft.casePath = path; renderAdvanced(); }
  },
  "case-report": async report => {
    const path = historyPath;
    const result = await api("/api/case/report?" + new URLSearchParams({ case: path, report }));
    const text = report.endsWith(".json") && !result.truncated ? JSON.stringify(JSON.parse(result.content), null, 2) : result.content;
    panel("Saved report", report, "case-report",
      (result.truncated ? notice("Preview shortened", "Open the saved file to read the full report.") : "") +
      `<pre class="operation-output">${escape(text)}</pre>` + finderNotice() + toolsError(),
      actions(connection.finder ? button("Show in Finder", "case-report-finder", { value: report }) : ""));
  },
  "case-report-finder": report => api("/api/open_case", { path: historyPath, report }),
  disconnect: async () => { await api("/api/disconnect", {}); dismissModal(); await tick(); },
  diagnostics: async () => {
    panel("Diagnostics", "Check ADB, the selected transport and recorded activity.", "diagnostics", '<p role="status">Collecting local diagnostics…</p>');
    try {
      const diagnostics = await api("/api/diagnostics", undefined, true);
      if (modal !== "diagnostics") return;
      panel("Diagnostics", "Check ADB, the selected transport and recorded activity.", "diagnostics",
        `<pre class="operation-output">${escape(diagnostics)}</pre>` + toolsError(),
        actions(button("Export redacted diagnostics", "export-diagnostics")));
    } catch (error) {
      if (modal === "diagnostics") panel("Diagnostics", "", "diagnostics", notice("Couldn’t collect diagnostics", error.message, "warning"),
        actions(button("Try again", "diagnostics")));
    }
  },
  "export-diagnostics": async () => download("android-rescue-diagnostics.txt", await api("/api/diagnostics/export", undefined, true)),
  destination: () => showModal("Change destination", "Choose a Mac folder for the reviewed copy.",
    form("destination", formField("Mac output folder", "output_dir", draft().destination || connection.settings?.output_dir || "~/AndroidRescue"), "Review new destination")),
};

const toolForms = {
  settings: async values => {
    const maxWorkers = Number(values.max_workers);
    if (!Number.isInteger(maxWorkers) || maxWorkers < 1 || maxWorkers > 12) throw new Error("Choose a worker limit from 1 to 12.");
    await api("/api/settings", { ...values, max_workers: maxWorkers });
    cancelReview();
    dismissModal();
    await tick();
    announce("Settings saved.");
  },
  destination: async ({ output_dir }) => {
    const input = reviewInput;
    cancelReview();
    draft().destination = output_dir;
    dismissModal();
    await beginReview(input, reviewBack);
  },
  "advanced-review": async values => {
    const state = advancedDraft;
    state.destination = values.destination || state.destination;
    state.casePath = values.case;
    const payload = state.id === "hash" ? { action: state.id, case: state.casePath } :
      { action: state.id, inventory: state.data.inventory, generation: state.data.generation,
        destination: state.destination, selected: [...state.selected] };
    const review = await api("/api/advanced/review", payload);
    if (modal === "advanced-flow" && advancedDraft === state) showAdvancedReview(review);
  },
  "advanced-start": async ({ review }) => {
    const { id } = await api("/api/advanced/start", { review });
    outboundDraft = null;
    pollTransfers();
    if (modal === "advanced-review") await showActivityResults(id);
  },
};

$("dialog").addEventListener("input", ({ target }) => {
  if (target.id !== "advanced-query" || !advancedDraft) return;
  advancedDraft.query = target.value;
  renderApps();
});
$("dialog").addEventListener("change", ({ target }) => {
  if (target.id === "history-case") {
    historyPath = target.value;
    renderCase();
  } else if (target.id === "advanced-filter") {
    advancedDraft.filter = target.value;
    renderApps();
  } else if (target.id === "advanced-all") {
    for (const row of visibleApps(advancedDraft)) {
      if (advancedDraft.id === "appdata" && row.status !== "accessible") continue;
      if (target.checked) advancedDraft.selected.add(row.id);
      else advancedDraft.selected.delete(row.id);
    }
    renderApps();
  } else if (target.dataset.app) {
    if (target.checked) advancedDraft.selected.add(target.dataset.app);
    else advancedDraft.selected.delete(target.dataset.app);
    renderApps();
  } else if (target.name === "scope" && modal === "advanced-flow") {
    if (target.checked) advancedDraft.selected.add(target.value);
    else advancedDraft.selected.delete(target.value);
    updateAdvancedReview();
  } else if (target.name === "case" && modal === "advanced-flow") updateAdvancedReview();
});

const appActions = { ...workspaceActions, ...filesActions, ...catalogActions, ...transferActions, ...terminalActions, ...toolsActions, ...outboundActions, ...shareActions };
const formActions = { ...connectionForms, ...fileForms, ...terminalForms, ...toolForms, outbound: reviewOutbound };
function actionFor(action) { return appActions[action]; }
$("brand-mark").innerHTML = icon("rescue");
render();
tick();
setInterval(tick, 750);
pollTransfers();
setInterval(pollTransfers, 750);
setInterval(refreshActivity, 1000);
