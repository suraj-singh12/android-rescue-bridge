// Share: choose on this Mac, review, send and verify inside the workspace.
// The server owns the immutable review and the operation. This file only keeps the draft.
const share = { picks: [], info: new Map(), phone: "/sdcard/Download", stage: "choose", review: null, checking: false,
  error: "", op: "", detail: null, browse: null, manual: "", starting: false, page: 0, open: new Set(), inspecting: 0, nonce: 0 };
try {
  const saved = JSON.parse(sessionStorage.getItem("share-draft") || "{}");
  if (Array.isArray(saved.picks)) share.picks = saved.picks.filter(pick => typeof pick?.path === "string");
  if (typeof saved.phone === "string") share.phone = saved.phone;
  if (typeof saved.op === "string" && saved.op) { share.op = saved.op; share.stage = "job"; }
} catch { /* private window */ }
function keepShare() {
  try {
    sessionStorage.setItem("share-draft", JSON.stringify({ picks: share.picks, phone: share.phone, op: share.stage === "job" ? share.op : "" }));
  } catch { /* private window */ }
}
const phoneLabel = path => ["Phone storage", ...path.split("/").filter(Boolean).slice(1)].join(" › ");
const shareSteps = index => `<ol class="steps share-steps" aria-label="Share progress">${["Choose", "Review", "Send", "Done"].map((name, i) =>
  `<li class="${i === index ? "step-current" : i < index ? "step-done" : ""}"${i === index ? ' aria-current="step"' : ""}>
    <span class="step-number">${i < index ? icon("check") : i + 1}</span><span>${name}</span></li>`).join("")}</ol>`;
const folderText = count => `${number.format(count)} ${count === 1 ? "folder" : "folders"}`;
const filesText = count => `${number.format(count)} ${count === 1 ? "file" : "files"}`;
const shareOp = () => share.detail?.id === share.op ? share.detail : sends.find(op => op.id === share.op);
const sharePage = body => `<div class="page share-page">${body}</div>`;

function sharePhone() {
  if (ready()) return `<div class="share-phone">${icon("phone")}<span><strong>${escape(model(selectedDevice))}</strong>
    <small>${selectedDevice.connection_kind === "wireless" ? "Wi-Fi" : "USB"} · Connected</small></span></div>`;
  return `<div class="share-phone offline">${icon("phone")}<span><strong>No phone connected</strong><small>${escape(connectionStatus())}</small></span></div>`;
}
function shareConnection() {
  if (ready()) return "";
  const state = connection.state, usable = (connection.devices || []).filter(row => row.adb_state === "device");
  const kept = share.picks.length ? " Your selection is kept." : "";
  const [title, body, ...controls] = state === "authorization_required" ?
      ["Approve the connection on your phone", "Unlock your phone and tap Allow when Android asks about USB debugging.",
        button("USB debugging help", "connection-help", { glyph: "help", key: "share-help" })] :
    state === "pairing_required" ? ["Finish Wi-Fi setup", "Pair this Mac in Wireless debugging, then connect.",
        button("Connect over Wi-Fi", "wifi", { glyph: "wifi", key: "share-wifi" })] :
    state === "device_mismatch" ? ["This is a different phone", "Reconnect the original phone, or choose this one on the Rescue page.",
        button("Go to Rescue", "connect-view", { tail: "arrow", key: "share-rescue" })] :
    usable.length > 1 || state === "ambiguous" ? ["Choose which phone to use", "More than one phone is available.",
        button("Choose a phone", "devices", { key: "share-devices" })] :
    usable.length ? ["Choose your phone", "Verify the phone before sending anything to it.", button("Choose a phone", "devices", { key: "share-devices" })] :
    ["reconnecting", "disconnected", "unresponsive"].includes(state) ? ["Your phone disconnected", "Reconnect it and keep it unlocked.",
        button("Check again", "refresh-connection", { key: "share-check" }), button("Connect over Wi-Fi", "wifi", { glyph: "wifi", key: "share-wifi" })] :
    ["connecting", "detecting"].includes(state) ? ["Checking your phone…", "This takes a moment."] :
    ["Connect your phone to send", "Use a USB data cable and unlock the phone, or connect over Wi-Fi.",
      button("Go to Rescue", "connect-view", { tail: "arrow", key: "share-rescue" }), button("Connect over Wi-Fi", "wifi", { glyph: "wifi", key: "share-wifi" })];
  return `<div class="notice share-connect"${state === "connecting" ? "" : ' role="status"'}>${icon("info")}<div><strong>${escape(title)}</strong><p>${escape(body + kept)}</p>
    ${controls.length ? actions(...controls) : ""}</div></div>`;
}

function pickRow(pick, index) {
  const info = share.info.get(pick.path), name = basename(pick.path);
  const twin = share.picks.some(other => other !== pick && basename(other.path) === name);
  const folder = info ? info.kind === "folder" : pick.kind === "folder";
  const bad = info && !["file", "folder"].includes(info.kind);
  const meta = !info ? "Checking…" : info.kind === "missing" ? "No longer on this Mac" : bad ? "Can’t be sent · not a regular file or folder" :
    folder ? [info.entries ? filesText(info.files) : "Empty folder", info.folders ? folderText(info.folders) : "", info.entries ? size(info.size) : ""].filter(Boolean).join(" · ") :
    size(info.size);
  const issue = info && folder && (info.links || info.unreadable) ?
    `${info.links + info.unreadable} ${info.links + info.unreadable === 1 ? "item" : "items"} inside can’t be sent (shortcuts or unreadable). Remove them on the Mac or choose the contents separately.` : "";
  const expandable = folder && info?.children?.length, open = expandable && share.open.has(pick.path);
  const more = expandable ? info.entries - info.children.length : 0;
  return `<li class="share-row${bad || issue ? " share-row-issue" : ""}" title="${escape(pick.path)}">
    ${expandable ? iconButton((open ? "Hide contents of " : "Show contents of ") + name, "share-expand", open ? "down" : "chevron",
      { value: pick.path, key: "share-expand-" + pick.path, attrs: `aria-expanded="${Boolean(open)}"` }) : '<span class="share-indent"></span>'}
    ${entryIcon(folder ? "folder" : "file", folder ? "folder-icon" : "")}
    <div class="share-name"><strong>${escape(name)}</strong>${twin ? `<small>in ${escape(parent(pick.path))}</small>` : ""}
      ${issue ? `<small class="share-issue">${escape(issue)}</small>` : ""}</div>
    <span class="share-meta">${escape(meta)}</span>
    ${iconButton("Remove " + name, "share-remove", "close", { value: index, key: "share-remove-" + pick.path })}</li>
    ${open ? `<li class="share-children"><ul>${info.children.map(child => `<li>${entryIcon(child.kind === "folder" ? "folder" : "file", child.kind === "folder" ? "folder-icon" : "")}
      <span class="share-name">${escape(child.name)}</span><span class="share-meta">${child.kind === "folder" ? (child.files ? filesText(child.files) + " · " + size(child.size) : "Empty folder") :
        child.kind === "file" ? size(child.size) : "Can’t be sent"}</span></li>`).join("")}</ul>
      ${more > 0 ? `<p class="share-more">and ${number.format(more)} more at this level</p>` : ""}</li>` : ""}`;
}
function shareTotals() {
  const known = share.picks.map(pick => share.info.get(pick.path)).filter(Boolean);
  const files = known.reduce((sum, info) => sum + (info.kind === "file" ? 1 : info.files || 0), 0);
  const folders = share.picks.filter(pick => (share.info.get(pick.path)?.kind || pick.kind) === "folder").length;
  const bytes = known.reduce((sum, info) => sum + (info.size || 0), 0);
  return [filesText(files), folders ? folderText(folders) : "", size(bytes)].filter(Boolean).join(" · ") +
    (known.length < share.picks.length ? " · counting…" : share.partial ? " · large selection, counted in part" : "");
}
function shareBlocker() {
  if (!share.picks.length) return "Add files or a folder to continue.";
  if (!ready()) return "Connect your phone to review and send.";
  const bad = share.picks.filter(pick => { const info = share.info.get(pick.path); return info && !["file", "folder"].includes(info.kind); });
  if (bad.length) return `Remove ${bad.length === 1 ? "the item" : "the items"} that can’t be sent.`;
  return "";
}
function manualPaths(native) {
  return `<details class="pick-manual share-manual" data-keep-open="share-paths"${native ? "" : " open"}>
    <summary data-key="share-paths-toggle">${native ? "Add by path instead" : "Add by path"}</summary>
    <label class="form-field"><span>One full Mac path per line</span>
      <textarea id="share-paths" rows="3" spellcheck="false" autocapitalize="off" placeholder="/Users/…" data-key="share-paths">${escape(share.manual)}</textarea></label>
    ${actions(button("Add paths", "share-paths", { key: "share-add-paths" }))}</details>`;
}
function shareChoose() {
  const native = connection.finder, blocker = shareBlocker(), any = share.picks.length;
  const add = small => actions(
    native ? button(any ? "Add files" : "Choose files", "share-pick", { value: "file", glyph: "file", key: "share-add-files", style: small ? "secondary" : "primary" }) : "",
    native ? button("Add folder", "share-pick", { value: "folder", glyph: "folder", key: "share-add-folder" }) : "");
  const shown = share.picks.slice(share.page, share.page + 50);
  return sharePage(`<div class="share-head">${intro("Share", "Send files and folders from this Mac to your phone.")}${sharePhone()}</div>
    ${shareSteps(0)}${shareConnection()}
    ${share.error ? notice("Couldn’t review this selection", share.error, "warning") : ""}
    <div class="share-grid">
      <section class="panel share-source" aria-label="From this Mac">
        <div class="panel-heading"><div><h2>From this Mac</h2><p>${any ? escape(shareTotals()) : "Nothing selected yet"}</p></div>${any ? add(true) : ""}</div>
        ${any ? `<ul class="share-list">${shown.map((pick, i) => pickRow(pick, share.page + i)).join("")}</ul>
            ${any > 50 ? `<div class="list-paging"><span>${share.page + 1}–${share.page + shown.length} of ${any}</span>
              ${button("Previous page", "share-page", { value: share.page - 50, key: "share-previous", disabled: !share.page, style: "text" })}
              ${button("Next page", "share-page", { value: share.page + 50, key: "share-next", disabled: share.page + 50 >= any, style: "text" })}</div>` : ""}` :
          `<div class="empty-state share-empty"><span class="feature-icon">${icon("share")}</span><h2>Share with your phone</h2>
            <p>Choose files and folders from your Mac.${native ? "" : " Enter their full paths below."}</p>${add(false)}</div>`}
        <div class="share-source-foot">${manualPaths(native)}
          ${any ? button("Clear all", "share-clear", { style: "text", key: "share-clear" }) : ""}</div>
      </section>
      <section class="panel share-destination" aria-label="To your phone">
        <div class="panel-heading"><div><h2>To your phone</h2><p>${escape(ready() ? model(selectedDevice) : "No phone connected")}</p></div>${entryIcon("phone")}</div>
        <div class="destination-body"><div class="destination-path" title="${escape(share.phone)}">${entryIcon("folder", "folder-icon")}
          <div><small>Destination</small><strong>${escape(phoneLabel(share.phone))}</strong></div></div>
          ${button("Change", "share-browse", { key: "share-browse", disabled: !ready(), tail: "chevron" })}
          <p class="share-note">Nothing on the phone is replaced. Folders keep their names and contents.</p></div>
      </section>
    </div>
    <div class="page-actions share-actions"><p class="share-hint" id="share-hint">${escape(share.checking ? "Checking files on this Mac…" : blocker)}</p>
      ${actions(share.checking ? button("Cancel", "share-cancel-review", { style: "text", key: "share-cancel-review" }) : "",
        button(share.checking ? "Checking…" : "Review", "share-review", { style: "primary", tail: share.checking ? undefined : "arrow", key: "share-review",
          disabled: Boolean(blocker) || share.checking, attrs: 'aria-describedby="share-hint"' }))}</div>`);
}

function shareBrowse() {
  const b = share.browse, crumbs = ["/sdcard"];
  for (const segment of b.path.split("/").filter(Boolean).slice(1)) crumbs.push(crumbs.at(-1) + "/" + segment);
  const folders = b.entries.filter(row => row.kind === "D" && !(b.path === "/sdcard" && row.name === "Android"));
  return sharePage(`<div class="share-head">${intro("Choose a phone folder", "Pick where the selection goes on " + model(selectedDevice) + ".")}${sharePhone()}</div>
    <section class="panel browser-panel share-browser" aria-label="Phone folders">
      <div class="browser-toolbar"><div class="browser-location">
        ${iconButton("Up one folder", "share-folder", "up", { value: parent(b.path), key: "share-up", disabled: b.path === "/sdcard" })}
        <nav class="breadcrumbs" aria-label="Folder breadcrumb">${crumbs.map((path, i) => i === crumbs.length - 1 ?
          `<span aria-current="location">${escape(i ? basename(path) : "Phone storage")}</span>` :
          button(i ? basename(path) : "Phone storage", "share-folder", { style: "crumb", value: path, key: "share-crumb-" + path }) + icon("chevron")).join("")}</nav></div></div>
      ${b.error ? notice("Can’t open this folder", b.error, "warning") : ""}
      ${b.partial && !b.loading ? notice("Some folders may be missing", "The phone returned a partial list of this folder. A folder that isn’t shown can’t be chosen here.", "warning") : ""}
      ${b.loading ? '<p class="history-empty" role="status">Opening folder…</p>' : folders.length ?
        `<ul class="share-folders">${folders.map(row => `<li><button type="button" class="share-folder" data-act="share-folder" data-value="${escape(row.path)}"
          data-key="share-open-${escape(row.path)}">${entryIcon("folder", "folder-icon")}<span>${escape(row.name)}</span>${icon("chevron")}</button></li>`).join("")}</ul>` :
        '<p class="history-empty">No folders inside. You can send to this folder.</p>'}
      <details class="share-raw"><summary>Path on the phone</summary><code>${escape(b.path)}</code></details>
    </section>
    <div class="page-actions share-actions">${button("Cancel", "share-browse-cancel", { glyph: "back", key: "share-browse-cancel" })}
      ${button("Choose “" + (b.path === "/sdcard" ? "Phone storage" : basename(b.path)) + "”", "share-browse-choose",
        { style: "primary", key: "share-browse-choose", disabled: b.loading || Boolean(b.error) })}</div>`);
}

function shareReview() {
  const r = share.review, retry = (r.attempt || 1) > 1, stale = !ready() || r.generation !== generation();
  const relative = name => name.startsWith(r.phone + "/") ? name.slice(r.phone.length + 1) : name;
  const files = r.items.filter(item => !item.directory).length, empty = r.items.length - files;
  const conflicts = new Set(r.conflicts || []);
  const roots = new Map();
  for (const item of r.items) {
    const rel = relative(item.name), top = rel.split("/")[0], row = roots.get(top) || { files: 0, size: 0, folder: rel.includes("/") || item.directory, conflicts: 0 };
    row.files += item.directory ? 0 : 1; row.size += item.size; row.conflicts += conflicts.has(item.name) ? 1 : 0;
    roots.set(top, row);
  }
  const top = [...roots].slice(0, 50);
  const listed = r.items.slice(share.page, share.page + 50);
  const sendable = r.items.length - conflicts.size;
  return sharePage(`<div class="share-head">${intro(retry ? "Ready to send the rest" : "Ready to send",
      retry ? "Only items that weren’t confirmed are sent. Nothing is sent twice." : "Check the selection and the destination, then send.")}${sharePhone()}</div>
    ${shareSteps(1)}
    ${stale ? notice("The phone connection changed", "Go back and review again before sending.", "warning") : ""}
    <div class="share-facts job-facts"><div>${icon("phone")}<span><small>Phone</small><strong>${escape(r.device.Model)}</strong></span></div>
      <div title="${escape(r.phone)}">${icon("folder")}<span><small>Destination</small><strong>${escape(phoneLabel(r.phone))}</strong></span></div></div>
    <div class="metrics share-metrics count-${conflicts.size ? 4 : 3}"><div><strong>${number.format(files)}</strong><span>${files === 1 ? "File" : "Files"}</span></div>
      <div><strong>${number.format([...roots.values()].filter(row => row.folder).length)}</strong><span>Selected folders</span></div>
      <div><strong>${escape(size(r.total))}</strong><span>Total size</span></div>
      ${conflicts.size ? `<div><strong>${number.format(conflicts.size)}</strong><span>Already on phone</span></div>` : ""}</div>
    ${retry && r.kept ? notice(`${itemText(r.kept)} already confirmed`, "They stay on the phone and won’t be sent again.") : ""}
    ${r.skipped?.length ? notice(`${itemText(r.skipped.length)} left out`,
      "Changed or missing on this Mac since the first review. Start a new share for " + (r.skipped.length === 1 ? "it." : "them."), "warning") : ""}
    ${conflicts.size ? notice(conflicts.size === 1 ? "1 name is already in use on the phone" : `${number.format(conflicts.size)} names are already in use on the phone`,
      (sendable ? `Nothing is replaced. ${conflicts.size === 1 ? "That item is" : "Those items are"} skipped and the other ${itemText(sendable)} will be sent. ` :
        "Nothing is replaced, so there is nothing to send here. ") + "To send everything, go back and choose another folder, or rename the items.", "warning") : ""}
    <section class="panel share-reviewed" aria-label="Selection">
      <div class="panel-heading"><div><h2>${retry ? "Remaining" : "Selection"}</h2>
        <p>${escape([filesText(files), empty ? `${empty} empty ${empty === 1 ? "folder" : "folders"}` : "", size(r.total)].filter(Boolean).join(" · "))}</p></div></div>
      <ul class="share-list">${top.map(([name, row]) => `<li class="share-row"><span class="share-indent"></span>${entryIcon(row.folder ? "folder" : "file", row.folder ? "folder-icon" : "")}
        <div class="share-name"><strong>${escape(name)}</strong>${row.conflicts ? `<small class="share-issue">${row.folder ? `${row.conflicts} inside already on the phone` : "Already on the phone · will be skipped"}</small>` : ""}</div>
        <span class="share-meta">${escape(row.folder ? (row.files ? filesText(row.files) + " · " + size(row.size) : "Empty folder") : size(row.size))}</span></li>`).join("")}</ul>
      ${roots.size > 50 ? `<p class="share-more">and ${number.format(roots.size - 50)} more selected items</p>` : ""}
      <details class="review-disclosure" data-keep-open="share-all"><summary data-key="share-all">${icon("chevron")}<span>Every item · ${number.format(r.items.length)}</span></summary>
        <ul class="review-file-list">${listed.map(item => `<li class="manifest-file">${entryIcon(item.directory ? "folder" : "file")}<div>
          <strong>${escape(relative(item.name))}</strong><span>${item.directory ? "Empty folder" : size(item.size)}${conflicts.has(item.name) ? " · already on the phone, skipped" :
            item.check ? " · checked on the phone first" : ""}</span></div></li>`).join("")}</ul>
        ${r.items.length > 50 ? `<div class="list-paging"><span>${share.page + 1}–${share.page + listed.length} of ${number.format(r.items.length)}</span>
          ${button("Previous page", "share-page", { value: share.page - 50, key: "share-previous", disabled: !share.page, style: "text" })}
          ${button("Next page", "share-page", { value: share.page + 50, key: "share-next", disabled: share.page + 50 >= r.items.length, style: "text" })}</div>` : ""}</details>
    </section>
    <div class="page-actions share-actions">${button("Back", "share-back", { glyph: "back", key: "share-back" })}
      ${button(retry ? "Send remaining" : "Send", "share-send", { style: "primary", tail: "arrow", key: "share-send", disabled: stale || !sendable || share.starting })}</div>`);
}

function shareJob() {
  const op = shareOp();
  if (!op) return sharePage(`<div class="share-head">${intro("Share", share.missing ? "This send is no longer available." : "Opening…")}${sharePhone()}</div>
    ${share.missing ? actions(button("Share more", "share-new", { style: "primary", key: "share-new" })) : ""}`);
  const rows = op.result?.items || [], live = activeStates.has(op.state), good = op.state === "completed";
  const done = rows.filter(row => row.status === "completed"), open = rows.filter(row => row.status !== "completed");
  const left = open.filter(row => !row.carried).length, total = rows.length || op.result?.item_count || op.result?.total_categories || 0;
  const confirmed = rows.length ? done.length : op.result?.confirmed ?? 0;
  const unit = count => rows.some(row => row.directory || row.verification === "folder") ? itemText(count) : countText(count);
  const relative = name => op.phone && name.startsWith(op.phone + "/") ? name.slice(op.phone.length + 1) : name;
  const now = rows.find(row => row.status === "running");
  const bytes = rows.reduce((sum, row) => sum + (row.size || 0), 0), sent = done.reduce((sum, row) => sum + (row.size || 0), 0);
  const sizeOnly = done.filter(row => row.verification === "size").length;
  const device = op.device || "your phone";
  const title = live ? (op.state === "queued" ? "Waiting to send" : "Sending to " + device) : good ? "Sent to your phone" :
    op.state === "partial" || (op.state === "failed" && confirmed) ? "Sent with issues" : sendTitle(op).replace(/…$/, "");
  const summary = live ? (total ? `${confirmed} of ${unit(total)} sent` : "Preparing…") :
    good ? `${unit(total)} delivered successfully.` + (sizeOnly ? ` ${sizeOnly === total ? "Checked" : sizeOnly + " checked"} by size only, because this phone can’t report SHA-256.` :
      " Each one was checked against the reviewed copy.") : sentExplanation(op, rows, left);
  const count = (...states) => open.filter(row => states.includes(row.status)).length;
  const metrics = [["Verified", done.length], ["Not confirmed", count("uncertain", "interrupted")], ["Not sent", count("pending", "running")],
    ["Failed", count("failed")], ["Name in use", count("conflict")]].filter(([, n], i) => i === 0 || n);
  const failure = !rows.length && !live ? op.error || op.result?.detail : "";
  const issues = open.slice(0, 50);
  return sharePage(`<div class="share-head">${intro("Share", "")}${sharePhone()}</div>${shareSteps(live ? 2 : 3)}
    <section class="panel job-card share-job${live || good ? "" : " attention-job"}">
      <div class="page-intro"><div class="feature-icon">${icon(live ? "share" : good ? "check" : "alert")}</div>
        <h2 class="share-title" tabindex="-1" data-key="share-title">${escape(title)}</h2><p${live ? ' aria-live="polite"' : ""}>${escape(summary)}</p></div>
      <div class="job-facts"><div>${icon("phone")}<span><small>Phone</small><strong>${escape(device)}</strong></span></div>
        <div title="${escape(op.phone || "")}">${icon("folder")}<span><small>Destination</small><strong>${escape(op.phone ? phoneLabel(op.phone) : "—")}</strong></span></div></div>
      ${live ? `<div class="job-progress"><div><strong>${escape(!now ? "Getting ready" : ["checking", "publishing"].includes(now.stage) ? "Checking " + relative(now.label) : "Sending " + relative(now.label))}</strong>
          <span>${bytes ? escape(size(sent) + " of " + size(bytes) + " confirmed") : ""}</span></div>
          <progress aria-label="Items sent" value="${confirmed}" max="${Math.max(1, total)}"></progress></div>
          <p class="share-note">You can use Files, Transfers and Terminal while this runs. Each item is checked on the phone before it counts as sent.</p>` :
        open.length ? `<div class="metrics share-metrics count-${metrics.length}">${metrics.map(([label, n]) => `<div><strong>${number.format(n)}</strong><span>${label}</span></div>`).join("")}</div>` : ""}
      ${failure ? notice("Couldn’t start sending", failure, "warning") : ""}
      ${!live && (op.attempt || 1) > 1 ? `<p class="share-note">Attempt ${op.attempt}. Items confirmed earlier were kept and not sent again.</p>` : ""}
      ${!live && issues.length ? `<h3 class="share-subhead">Needs attention</h3><ul class="sent-list">${issues.map(row => sentRow(op, row)).join("")}</ul>
        ${open.length > 50 ? `<p class="share-more">and ${number.format(open.length - 50)} more. View details lists every item.</p>` : ""}` : ""}
      ${!live && done.length ? `<details class="sent-more share-verified" data-keep-open="share-verified"${!open.length && done.length <= 8 ? " open" : ""}>
        <summary data-key="share-verified">${escape(unit(done.length))} verified on the phone</summary>
        <ul class="sent-list">${done.slice(0, 100).map(row => sentRow(op, row)).join("")}</ul>
        ${done.length > 100 ? `<p class="share-more">and ${number.format(done.length - 100)} more. View details lists every item.</p>` : ""}</details>` : ""}
      <div class="job-actions actions">${live ? button("Cancel send", "share-cancel", { value: op.id, key: "share-cancel" }) : [
        op.retry ? button(`Retry remaining ${itemText(left)}`, "share-retry", { value: op.id, style: "primary", key: "share-retry", disabled: op.retry !== "ready" || share.checking,
          attrs: op.retry === "ready" ? "" : 'aria-describedby="share-retry-hint"' }) : "",
        // Only while the phone that received this send is the verified one. Files always shows the current phone.
        op.phone && ready() && (op.connection_generation === generation() || op.retry === "ready") ?
          button("Open phone folder", "share-open-folder", { value: op.phone, glyph: "folder", style: good ? "primary" : "secondary", key: "share-open-folder" }) : "",
        button("Share more", "share-new", { key: "share-new" })].join("")}
        ${button("View details", "activity-results", { value: op.id, style: "text", key: "share-details" })}</div>
      ${!live && op.retry === "reconnect" ? `<p class="share-note" id="share-retry-hint">Retry becomes available when the same phone is connected and verified again.</p>` : ""}
    </section>`);
}

function shareView() {
  return share.stage === "job" && share.op ? shareJob() : share.stage === "review" && share.review ? shareReview() :
    share.stage === "browse" && share.browse && ready() ? shareBrowse() : shareChoose();
}
function paintShare(focus) {
  if (route === "share" && !power()) { renderContent(); if (focus) focusKey(focus) || $("content").querySelector("h1")?.focus({ preventScroll: true }); }
}
function shareStage(stage, focus) {
  share.stage = stage; share.page = 0;
  keepShare();
  if (route === "share") { renderContent(); $("content").scrollTop = 0; }
  if (focus !== false) (focus && focusKey(focus)) || $("content").querySelector("h1, .share-title")?.focus({ preventScroll: true });
}

async function inspectPicks() {
  const wanted = share.picks.filter(pick => !share.info.has(pick.path)).map(pick => pick.path);
  if (!wanted.length) return;
  const nonce = ++share.inspecting;
  try {
    for (let start = 0; start < wanted.length; start += 500) {
      const { items, partial } = await api("/api/outbound/inspect", { paths: wanted.slice(start, start + 500) });
      for (const item of items) share.info.set(item.path, item);
      share.partial = share.partial || partial;
    }
  } catch (error) {
    for (const path of wanted) share.info.set(path, { kind: "missing" });
    announce(error.message);
  }
  if (nonce === share.inspecting) paintShare();
}
function addSharePicks(paths, kind) {
  const known = new Set(share.picks.map(pick => pick.path));
  let added = 0;
  for (const raw of paths) {
    const path = raw.trim().replace(/(.)\/+$/, "$1");
    if (path && !known.has(path)) { known.add(path); share.picks.push({ path, kind }); added++; }
  }
  share.error = "";
  keepShare();
  inspectPicks();
  return added;
}
function resetShareReview() {
  share.nonce++;
  share.review = null; share.checking = false; share.starting = false; share.bound = null;
}
function openShare(destination) {
  if (power()) switchMode("basic");
  const live = share.stage === "job" && activeStates.has(shareOp()?.state);
  if (!live && share.stage !== "choose") { resetShareReview(); share.stage = "choose"; share.op = ""; }
  if (destination && !live) share.phone = destination;
  keepShare();
  navigate("share");
  inspectPicks();
}
function showShareJob(id) {
  resetShareReview();
  share.op = id; share.detail = null; share.missing = false; share.stage = "job";
  keepShare();
  if (power()) switchMode("basic");
  navigate("share");
  updateShareJob();
}
// A changed connection never inherits a review made for the previous one. The draft stays.
function shareConnectionChanged() {
  // A retry can be asked for the returned phone before this page has heard of its new connection. That review is current.
  if ((share.review || share.checking) && share.bound !== generation() && share.bound !== "retry") {
    resetShareReview();
    if (share.stage === "review") share.stage = "choose";
    if (route === "share") announce("Phone connection changed. Review the selection again before sending.");
  }
  if (share.stage === "browse") { share.stage = "choose"; share.browse = null; }
}
async function loadShareFolder(path) {
  const bound = generation(), browse = share.browse = { path, entries: share.browse?.entries || [], loading: true, error: "" };
  share.stage = "browse";
  paintShare();
  try {
    const result = await api("/api/storage/folder?" + new URLSearchParams({ path, generation: bound }));
    if (share.browse !== browse) return;
    const short = result.path.replace(/^\/storage\/(emulated\/0|self\/primary)(?=\/|$)/, "/sdcard");
    Object.assign(browse, { path: short, loading: false, partial: Boolean(result.partial),
      entries: result.entries.map(row => ({ ...row, path: short + "/" + row.name })) });
  } catch (error) {
    if (share.browse !== browse) return;
    Object.assign(browse, { loading: false, error: error.message, entries: [] });
  }
  paintShare();
  focusKey("share-browse-choose") || focusKey("share-up");
}
let shareJobPolling = false;
async function updateShareJob() {
  if (shareJobPolling || share.stage !== "job" || !share.op || route !== "share" || power()) return;
  shareJobPolling = true;
  const id = share.op;
  try {
    const { operations: [op] } = await api("/api/operations?" + new URLSearchParams({ id }));
    if (share.op !== id) return;
    share.missing = !op;
    if (op) share.detail = op;
    if (!op) { share.op = ""; share.stage = "choose"; keepShare(); }
    paintShare();
  } catch { /* the next poll reports connection problems */ } finally { shareJobPolling = false; }
}
// After a reload, a send that is still running is shown again instead of an empty page.
function adoptShareJob() {
  if (share.adopted) return;
  share.adopted = true;
  const live = sends.find(op => op.kind === "send" && activeStates.has(op.state));
  if (live && share.stage === "choose" && !share.picks.length) { share.op = live.id; share.stage = "job"; keepShare(); }
  // After a reload, return to the send that is still running instead of the first page.
  if (share.stage === "job" && activeStates.has(shareOp()?.state) && route === "rescue" && step !== "job" && !power()) navigate("share");
  inspectPicks();
}
async function beginShareReview(request, focus) {
  const nonce = ++share.nonce;
  share.checking = true; share.error = "";
  paintShare();
  try {
    const review = await request();
    if (nonce !== share.nonce) return;
    share.review = review; share.checking = false;
    shareStage("review");
  } catch (error) {
    if (nonce !== share.nonce) return;
    share.checking = false;
    if (share.stage === "job") announce(error.message); else share.error = error.message;
    paintShare(focus);
  }
}

const shareActions = {
  send: () => openShare(route === "browse" && ready() && /^\/(sdcard|storage\/emulated\/0)(\/(?!Android(\/|$))|$)/.test(draft().path || "") ?
    draft().path.replace(/^\/storage\/emulated\/0/, "/sdcard") : ""),
  "share-pick": async kind => {
    const { paths } = await api("/api/outbound/choose", { kind });
    addSharePicks(paths, kind);
    paintShare(kind === "folder" ? "share-add-folder" : "share-add-files");
  },
  "share-paths": () => {
    const lines = share.manual.split("\n").map(line => line.trim()).filter(Boolean);
    if (!lines.length) throw new Error("Enter at least one path.");
    if (lines.some(line => !line.startsWith("/"))) throw new Error("Use full paths that start with /");
    addSharePicks(lines, "path");
    share.manual = "";
    paintShare("share-paths");
  },
  "share-remove": index => {
    const [gone] = share.picks.splice(Number(index), 1);
    share.info.delete(gone.path); share.open.delete(gone.path); share.error = "";
    if (share.page >= share.picks.length) share.page = Math.max(0, share.page - 50);
    keepShare();
    paintShare();
    const next = $("content").querySelectorAll('[data-act="share-remove"]');
    (next[Math.min(Number(index) - share.page, next.length - 1)] || $("content").querySelector('[data-key="share-add-files"], #share-paths'))?.focus();
  },
  "share-clear": () => {
    share.picks = []; share.info.clear(); share.partial = false; share.open.clear(); share.page = 0; share.error = "";
    keepShare();
    paintShare("share-add-files");
  },
  "share-expand": path => { share.open.has(path) ? share.open.delete(path) : share.open.add(path); paintShare("share-expand-" + path); },
  "share-page": value => { share.page = Math.max(0, Number(value)); paintShare(); },
  "share-browse": () => loadShareFolder(share.phone),
  "share-folder": path => loadShareFolder(path),
  "share-browse-cancel": () => { share.browse = null; shareStage("choose", "share-browse"); },
  "share-browse-choose": () => { share.phone = share.browse.path; share.browse = null; share.error = ""; shareStage("choose", "share-browse"); },
  "share-review": () => {
    if (share.checking || shareBlocker()) return;
    if (share.manual.trim()) shareActions["share-paths"]();
    const bound = share.bound = generation();
    return beginShareReview(() => api("/api/outbound/review", { action: "send", generation: bound,
      paths: share.picks.map(pick => pick.path), phone: share.phone }), "share-review");
  },
  "share-cancel-review": () => { resetShareReview(); paintShare("share-review"); },
  "share-back": () => {
    const retry = (share.review?.attempt || 1) > 1;
    resetShareReview();
    shareStage(retry && share.op ? "job" : "choose", retry ? "share-retry" : "share-review");
  },
  "share-send": async () => {
    const review = share.review;
    if (!review || share.starting) return;
    share.starting = true;
    paintShare();
    try {
      const { id } = await api("/api/advanced/start", { review: review.review });
      if ((review.attempt || 1) === 1) { share.picks = []; share.info.clear(); share.partial = false; share.open.clear(); }
      share.review = null; share.op = id; share.detail = null; share.missing = false;
      shareStage("job");
      pollTransfers();
      await updateShareJob();
    } catch (error) {
      share.error = error.message; share.review = null;
      shareStage("choose", "share-review");
    } finally { share.starting = false; }
  },
  "share-cancel": async id => { await api("/api/operation/cancel", { id }); await updateShareJob(); },
  "share-retry": async id => {
    if (share.checking) return;
    if ($("dialog").open) dismissModal(false);
    if (share.op !== id || share.stage !== "job" || route !== "share") showShareJob(id);
    share.bound = "retry";
    await beginShareReview(async () => {
      // The verified phone may have returned since the last connection poll. Ask for its current generation.
      const { operations: [op] } = await api("/api/operations?" + new URLSearchParams({ id }));
      share.bound = op?.retry_generation ?? generation();
      return api("/api/advanced/retry", { id, generation: share.bound });
    }, "share-retry");
  },
  "share-open-folder": path => { navigate("browse"); return loadFolder(path); },
  "share-new": () => { share.op = ""; share.detail = null; openShare(); focusKey("share-add-files") || focusKey("share-paths"); },
  "share-show": showShareJob,
};

document.addEventListener("input", event => { if (event.target.id === "share-paths") share.manual = event.target.value; });
document.addEventListener("keydown", event => {
  if (event.key !== "Escape" || route !== "share" || power() || $("dialog").open || !$("content").contains(event.target)) return;
  if (share.stage === "browse") shareActions["share-browse-cancel"]();
  else if (share.stage === "review") shareActions["share-back"]();
  else if (share.checking) shareActions["share-cancel-review"]();
});
setInterval(updateShareJob, 700);
