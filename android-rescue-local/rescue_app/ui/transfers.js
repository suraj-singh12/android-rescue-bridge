const liveTransfer = new Set(["queued", "preparing", "copying", "checking"]);
const recoverableTransfer = new Set(["interrupted", "partial", "failed", "cancelled"]);
let review = null, reviewInput = null, reviewBack = "browse", acknowledged = false, reviewRequest = 0;
const reviewTitle = "Review your selection";
const transferTitle = job => ({
  queued: "Copy queued", preparing: "Preparing your copy…", copying: "Copying…", checking: "Checking saved files…",
  interrupted: "Interrupted — phone disconnected", complete: "Copy complete",
  partial: "Copy finished with issues", failed: "No files saved", cancelled: "Copy cancelled",
})[job.state] || job.state;
const latest = job => job.attempts.at(-1);
const totalFiles = job => job.unique_saved + job.pending + job.failed;
const activeJob = () => transfers.find(job => liveTransfer.has(job.state) || job.state === "interrupted") || transfers[0];
const shownJob = () => {
  const summary = transfers.find(job => job.id === selectedJob);
  return jobDetail?.id === selectedJob && (!summary || summary.state === jobDetail.state &&
    latest(summary).number === latest(jobDetail).number && !liveTransfer.has(summary.state)) ? jobDetail : summary;
};
const samePhone = job => ready() && identityKey(job.scope.identity) === selectedIdentity;
const attemptProcess = job => connection.operations?.find(op => op.id === latest(job).operation);
const waitingForRecheck = job => job.state === "interrupted" && samePhone(job) &&
  attemptProcess(job)?.connection_generation === generation();
const mayResume = job => samePhone(job) && !waitingForRecheck(job);

let scanning = null, partialAccepted = false, macCandidate = null, macAcknowledged = false, macPartial = false;
const reviewOffsets = { files: 0, exclusions: 0, coverage: 0, selection: 0 };
const reviewing = () => !power() && route === "rescue" && step === "review";
const fileCount = value => value?.file_count ?? value?.files?.length ?? 0;

function cancelReview() {
  ++reviewRequest;
  acknowledged = partialAccepted = false;
  const token = review?.review || scanning?.id;
  const bound = review?.generation ?? scanning?.generation;
  const tab = review?.scope.tab;
  review = scanning = null;
  if (token) api("/api/transfers/invalidate", { review: token, generation: bound, ...(tab ? { tab } : {}) }).catch(() => {});
  paintScan();
}

async function beginReview(selection, back) {
  cancelReview();
  const request = reviewRequest, bound = generation();
  reviewBack = back;
  reviewInput = selection;
  Object.keys(reviewOffsets).forEach(key => { reviewOffsets[key] = 0; });
  route = "rescue"; step = "review";
  scanning = { state: "running", generation: bound, phase: "Preparing review" };
  render();
  try {
    const destination = draft().destination;
    const scan = await api("/api/preflight/start", { ...selection, generation: bound, ...(destination ? { destination } : {}) });
    if (request !== reviewRequest || bound !== generation()) {
      await api("/api/transfers/invalidate", { review: scan.id, generation: bound });
      return;
    }
    Object.assign(scanning, scan);
    while (request === reviewRequest && bound === generation()) {
      const result = await api("/api/preflight?" + new URLSearchParams({ id: scan.id, generation: bound }));
      if (request !== reviewRequest || bound !== generation()) return;
      scanning = result;
      if (result.state === "ready") {
        review = result;
        scanning = null;
        render();
        if (reviewing() && !$("dialog").open && !$("terminal").contains(document.activeElement))
          $("content").querySelector("h1")?.focus({ preventScroll: true });
        return;
      }
      if (["failed", "cancelled"].includes(result.state)) {
        if (reviewing()) renderContent();
        paintScan();
        return;
      }
      paintScan();
      await new Promise(resolve => setTimeout(resolve, 350));
    }
  } catch (error) {
    if (request === reviewRequest) {
      scanning = { state: "failed", detail: error.message, generation: bound };
      render();
    }
  }
}

function paintScan() {
  const strip = $("scan-activity");
  const visible = (scanning || review && !review.scope.tab) && !reviewing();
  strip.hidden = !visible;
  if (visible) replace("scan-activity", `<div class="scan-strip"><span id="scan-strip-label"></span>
    ${button("View review", "view-scan", { style: "text" })}
    ${scanning?.state === "running" ? button("Cancel scan", "cancel-scan", { style: "text" }) : ""}</div>`);
  const label = $("scan-strip-label");
  if (label) setText(label, scanning ? scanLabel(scanning) : "Review ready");
  const status = $("scan-phase");
  if (!status || !scanning || !reviewing()) return;
  setText(status, scanLabel(scanning));
  setText($("scan-location"), scanning.location || "");
  setText($("scan-counts"), scanning.examined == null ? "" :
    `${number.format(scanning.examined)} ${scanning.examined === 1 ? "entry" : "entries"} checked · ${countText(scanning.matches)} found · ${size(scanning.known_bytes)} known size` +
    (scanning.unknown_sizes ? ` · ${scanning.unknown_sizes} unknown sizes` : ""));
  setText($("scan-coverage"), scanning.elapsed == null ? "" :
    `${scanning.roots_checked} locations checked · ${scanning.exclusions} exclusions · ${scanning.coverage} coverage issues · ${Math.floor(scanning.elapsed)}s elapsed`);
}
function scanLabel(scan) {
  if (scan.state === "failed" || scan.state === "cancelled") return scan.detail || "Scan ended before review";
  if (scan.state === "cancelling") return "Stopping scan…";
  return scan.phase || "Checking your selection…";
}

function scanPanel() {
  const ended = scanning && ["failed", "cancelled"].includes(scanning.state);
  return `<section class="panel scanning-panel"><h2 id="scan-phase" aria-live="polite">Preparing review</h2>
    ${ended ? "" : '<progress aria-label="Scanning selection"></progress>'}
    <p id="scan-location" class="item-path"></p><p id="scan-counts"></p><p id="scan-coverage" class="item-path"></p>
    ${ended ? button("Scan again", "retry-scan", { style: "secondary" }) : ""}</section>`;
}

const excludeLabel = reason => ({
  "permission-denied": "Permission denied", "unsafe-symlink": "Unsafe link", "directory-symlink": "Linked folder",
  "outside-readable-roots": "Outside readable storage", "no-readable-roots": "No readable storage",
  "no-category-matches": "No category matches", "enumeration-incomplete": "Incomplete folder listing",
  "exact-file-required": "Choose one exact file", "not-regular": "Not a regular file", "unsafe-canonical-path": "Path couldn’t be verified",
  empty: "Empty folder", missing: "Path not found", truncated: "Selection list truncated", unverified: "Couldn’t verify",
  "root-unavailable": "Storage unavailable", "metadata-incomplete": "Some file metadata could not be verified",
  "scan-stopped": "Scan stopped",
})[reason] || reason;

function pageControls(key, total, length, act = "review-page") {
  if (total <= 50) return "";
  const offset = act === "report-page" ? reportOffset : reviewOffsets[key];
  return `<div class="list-paging"><span>${number.format(offset + 1)}–${number.format(offset + length)} of ${number.format(total)}</span>
    ${button("Previous page", act, { value: key + ":" + (offset - 50), key: key + "-previous", disabled: offset === 0, style: "text" })}
    ${button("Next page", act, { value: key + ":" + (offset + 50), key: key + "-next", disabled: offset + length >= total, style: "text" })}</div>`;
}
function disclosure(key, title, rows, total, html, open = false) {
  if (!total) return "";
  return `<details class="review-disclosure ${key}" data-keep-open="${key}"${open ? " open" : ""}>
    <summary data-key="manifest-${key}">${icon("chevron")}<span>${escape(title)}</span></summary>
    <ul class="review-file-list">${rows.map(html).join("")}</ul>${pageControls(key, total, rows.length)}</details>`;
}
function excludedRow(item) {
  return `<li><strong>${escape(excludeLabel(item.reason))}</strong><span>${escape(item.path)}${item.detail ? " · " + escape(item.detail) : ""}</span></li>`;
}
function reviewPanels(value, isMac) {
  const { scope, files } = value;
  const count = fileCount(value), exclusions = value.exclusions || scope.exclusions || [];
  const coverage = value.coverage || scope.coverage || [];
  const exclusionsTotal = value.exclusion_count ?? exclusions.length;
  const coverageTotal = value.coverage_count ?? coverage.length;
  const rows = scope.paths.length ? scope.paths : scope.categories;
  const selected = isMac ? rows : rows.slice(reviewOffsets.selection, reviewOffsets.selection + 50);
  const picked = selected.map(path => {
    const item = files.find(row => row.path === path || row.requested_path === path);
    return `<div class="review-item">${entryIcon(item ? "file" : "folder")}<div>
      <strong>${escape(basename(path))}</strong><span class="item-path">${escape(path)}</span>
      <small>${item ? size(item.size) : "See the exact file list below"}</small></div>
      ${isMac ? "" : iconButton("Remove " + basename(path), "remove-review", "close", { value: path, key: "remove-review-" + path })}</div>`;
  }).join("");
  const total = `${countText(count)} · ${size(scope.known_bytes)} known size${scope.unknown_sizes ? " · " + scope.unknown_sizes + " unknown" : ""}`;
  return `<div class="review-grid">
    <section class="panel review-source"><div class="panel-heading"><div><h2>From your phone</h2><p>${escape(scope.device.model + " · " + scope.device.serial)}</p></div>${entryIcon("phone")}</div>
      <div class="review-items">${picked}</div>${pageControls("selection", rows.length, selected.length)}<div class="panel-foot"><strong>${total}</strong></div>
      ${disclosure("files", countText(count) + " in the exact list", files, count, file =>
        `<li class="manifest-file">${entryIcon("file")}<div><strong>${escape(basename(file.path))}</strong><span>${escape(file.path)} · ${size(file.size)}</span></div></li>`, !isMac)}
      ${disclosure("exclusions", `${exclusionsTotal} ${exclusionsTotal === 1 ? "item won’t" : "items won’t"} copy`,
        exclusions, exclusionsTotal, excludedRow, !count)}</section>
    <section class="panel review-destination"><div class="panel-heading"><div><h2>To your Mac</h2><p>${isMac ? "Exact file destination" : "Rescue destination"}</p></div>${entryIcon("mac")}</div>
      <div class="destination-body"><div class="destination-path"><strong>${escape(basename(scope.destination))}</strong><code>${escape(scope.destination)}${isMac && files.length ? "/" + escape(files[0].local_rel) : ""}</code></div>
      ${isMac ? "" : button("Change destination", "destination", { style: "text", tail: "chevron" })}</div></section></div>
    ${scope.partial ? `<section class="review-coverage">
      ${notice("Some folders couldn’t be fully checked", "Unknown files may remain. Only the files in this exact list can be copied.", "warning")}
      ${disclosure("coverage", "What couldn’t be checked", coverage, coverageTotal, excludedRow)}
      </section>` : ""}`;
}
function reviewAck(value, isMac = false) {
  const disabled = !ready() || !fileCount(value);
  const prefix = isMac ? "mac" : "review";
  return `<div class="review-authorization"><label class="ack"><input type="checkbox" id="${prefix}-ack" data-key="${prefix}-ack"${(isMac ? macAcknowledged : acknowledged) ? " checked" : ""}
    ${disabled ? " disabled" : ""}><span>I own this phone or have permission to copy these files.</span></label>
    ${value.scope.partial ? `<label class="ack"><input type="checkbox" id="${prefix}-partial" data-key="${prefix}-partial"${(isMac ? macPartial : partialAccepted) ? " checked" : ""}
      ${disabled ? " disabled" : ""}><span>I accept the incomplete scan and want to copy only the listed files.</span></label>` : ""}</div>`;
}
function canStart(isMac = false) {
  const candidate = isMac ? macCandidate : review;
  return ready() && fileCount(candidate) && (isMac ? macAcknowledged : acknowledged) &&
    (!candidate.scope.partial || (isMac ? macPartial : partialAccepted));
}

function reviewView() {
  const title = intro(reviewTitle, "Confirm what will be copied and where it will go on your Mac.");
  const scanningNow = scanning?.state === "running" || scanning?.state === "cancelling";
  const back = scanningNow ? button("Cancel scan", "cancel-scan", { glyph: "back", disabled: scanning.state === "cancelling" }) :
    button("Cancel", "review-back", { glyph: "back" });
  return `<div class="page review-page"><section class="review-sheet">
    <div class="rescue-scroll" role="region" aria-label="Review details" tabindex="0" data-rescue-scroll="review">
      ${steps(2)}<div class="review-heading">${title}</div>
      ${review ? reviewPanels(review, false) + reviewAck(review) : scanPanel()}
    </div>
    <div class="page-actions review-confirm">${back}
      ${button("Start copy", "start-copy", { style: "primary", tail: "arrow", disabled: !canStart() })}</div></section></div>`;
}

function macReview(value) {
  cancelMacReview();
  macCandidate = value;
  showModal(reviewTitle, "Confirm this exact file and its Mac directory.", reviewPanels(value, true) + reviewAck(value, true) +
    `<div class="dialog-actions">${button("Back to Mac ADB", "close-dialog")}${button("Start copy", "start-copy", { style: "primary", tail: "arrow", disabled: true })}</div>`, "mac-review", true);
}
function cancelMacReview() {
  const value = macCandidate;
  macCandidate = null;
  macAcknowledged = macPartial = false;
  if (value) api("/api/transfers/invalidate", {
    review: value.review, generation: value.generation, tab: value.scope.tab,
  }).catch(() => {});
}
document.addEventListener("change", event => {
  const id = event.target.id;
  if (!["review-ack", "review-partial", "mac-ack", "mac-partial"].includes(id)) return;
  const isMac = id.startsWith("mac-"), candidate = isMac ? macCandidate : review;
  const checked = event.target.checked && ready() && candidate?.generation === generation();
  if (id === "mac-ack") macAcknowledged = checked;
  else if (id === "mac-partial") macPartial = checked;
  else if (id === "review-ack") acknowledged = checked;
  else partialAccepted = checked;
  const start = $(isMac ? "dialog" : "content").querySelector('[data-act="start-copy"]');
  if (start) start.disabled = !canStart(isMac);
});

async function startCopy(_value, control) {
  const isMac = control.closest("#dialog") !== null;
  const value = isMac ? macCandidate : review;
  if (!value || !canStart(isMac) || value.generation !== generation()) return;
  const acceptPartial = isMac ? macPartial : partialAccepted;
  if (isMac) macAcknowledged = false;
  else acknowledged = false;
  control.disabled = true;
  try {
    const tab = value.scope.tab;
    const accepted = await api("/api/transfers/start", { review: value.review, generation: value.generation,
      acknowledged: true, accept_partial: acceptPartial, ...(tab ? { tab } : {}) });
    if (tab) {
      macCandidate = null;
      dismissModal(false);
      recordMacJob(tab, accepted.id);
      $("direct-command").focus();
    } else {
      review = null;
      if (reviewInput?.paths?.every(path => draft().selected.has(path))) {
        for (const path of reviewInput.paths) draft().selected.delete(path);
      }
      if (reviewInput?.categories) draft().categories.clear();
      await openJob(accepted.id);
    }
    await pollTransfers();
    await tick();
  } catch (error) {
    render();
    throw error;
  }
}

function activeStrip() {
  const job = activeJob();
  if (!job || route === "rescue" && step === "job" && selectedJob === job.id) return "";
  const live = liveTransfer.has(job.state);
  const warning = recoverableTransfer.has(job.state);
  return `<div class="active-strip ${warning ? "strip-warning" : ""}">
    <span class="strip-icon">${icon(warning ? "alert" : live ? "download" : "check")}</span>
    <div class="strip-copy"><strong>${escape(transferTitle(job))}</strong><span>${escape(job.scope.device.model)} · ${job.unique_saved} of ${totalFiles(job)} saved</span></div>
    ${live ? `<progress aria-label="Files saved" max="${Math.max(totalFiles(job), 1)}" value="${job.unique_saved}"></progress>` : ""}
    ${button(live || job.state === "interrupted" ? "View copy" : "View result", "show-job", { style: "text", tail: "chevron", value: job.id })}</div>`;
}

function historyView() {
  return `<div class="page">${intro("Transfers", "Saved files, interrupted copies and transfer reports.")}
    <section class="panel history-panel" aria-label="Transfers">${transfers.length ? transfers.map(job =>
      `<div class="history-row">${entryIcon("folder")}<div><strong>${escape(job.scope.device.model)} ${job.scope.mode === "mac" ? "· Mac ADB pull" : "Rescue"}</strong><small>${escape(job.scope.destination)}</small></div>
        <div>${pill(transferTitle(job), job.state === "complete" ? "green" : recoverableTransfer.has(job.state) ? "amber" : "")}
        <small>${job.unique_saved} of ${totalFiles(job)} saved · ${latest(job).number} ${latest(job).number === 1 ? "attempt" : "attempts"}</small></div>
        ${actions(button("View details", "show-job", { style: "text", value: job.id, key: "details-" + job.id }),
          button("View report", "report", { glyph: "file", value: job.id, key: "report-" + job.id }))}</div>`).join("") :
      `<div class="empty-state"><span class="feature-icon">${icon("history")}</span><h2>No rescues yet</h2><p>Rescues appear here when you start copying.</p>
        ${button("Go to Rescue", "connect-view", { tail: "arrow" })}</div>`}</section></div>`;
}

function verification(job) {
  if (!job.verification) return "";
  const count = status => job.verification[status] || 0;
  const labels = [["Checked on this Mac", count("verified")],
    ["Matched against phone", count("source-verified")],
    ["Phone comparison unavailable", count("source-unavailable") + count("locally-verified")],
    ["Source changed", count("source-changed")], ["Verification failed", count("verification-failed")]];
  return `<section class="verification-summary" aria-labelledby="verification-title"><h2 id="verification-title">Verification</h2><dl>
    ${labels.filter(([, total], i) => i < 3 || total).map(([label, total]) => `<div><dt>${label}</dt><dd>${total}</dd></div>`).join("")}</dl></section>`;
}

function jobView(job) {
  if (!job) return `<div class="page">${intro("Opening transfer…", "")}</div>`;
  const running = liveTransfer.has(job.state), retry = recoverableTransfer.has(job.state);
  const interrupted = job.state === "interrupted", counts = latest(job).counts;
  const description = interrupted ? `${countText(job.unique_saved)} saved. ${countText(job.pending + job.failed)} remaining. Incomplete files restart from the beginning.` :
    running ? job.state === "checking" ? "Checking local integrity and which files could be compared with the phone." :
      "You can browse files or use Terminal while this selection copies to your Mac." :
      job.unique_saved ? `${countText(job.unique_saved)} saved to your Mac.` : latest(job).detail || "This attempt left no saved files.";
  const paused = attemptProcess(job)?.state === "paused";
  const display = paused ? "Copy paused" : transferTitle(job);
  const metrics = [["Unique files saved", job.unique_saved], ["Copied this attempt", counts.copied],
    ["Checked and reused", counts.reused], [interrupted ? "Remaining" : "Failed files", interrupted ? job.pending + job.failed : job.failed]];
  if (!running && !interrupted) metrics.push(["Excluded items", job.excluded]);
  return `<div class="page job-page">${steps(running && job.state !== "checking" || interrupted ? 3 : 4)}
    <section class="panel job-card${retry ? " attention-job" : ""}">
      ${intro(display, description, retry ? "alert" : running ? "download" : "check")}
      <div class="job-facts"><div>${icon("phone")}<span><small>Source phone</small><strong>${escape(job.scope.device.model + " · " + job.scope.device.serial)}</strong></span></div>
        <div>${icon("mac")}<span><small>Mac destination</small><strong>${escape(job.scope.destination)}</strong></span></div></div>
      ${running ? `<div class="job-progress"><div><strong>${paused ? "Paused by operator" : job.state === "checking" ? "Checking file evidence" : "Saving files"}</strong>
        <span>${job.unique_saved} of ${totalFiles(job)} saved</span></div><progress aria-label="Files saved" value="${job.unique_saved}" max="${Math.max(1,totalFiles(job))}"></progress></div>` : ""}
      <div class="metrics${metrics.length === 5 ? " completion-metrics" : ""}">${metrics.map(([label, count]) => `<div><strong>${count}</strong><span>${label}</span></div>`).join("")}</div>
      ${running ? `<p class="row-note">${job.pending} pending</p>` : ""}
      ${(running || interrupted) && job.excluded ? `<p class="row-note">${job.excluded} excluded from this copy</p>` : ""}
      ${interrupted ? notice(mayResume(job) ? "Same phone verified" : waitingForRecheck(job) ? "Waiting for a fresh phone check" :
      ready() || connection.state === "device_mismatch" || connection.devices?.some(row => row.adb_state === "device" && row.serial !== job.scope.device.serial) ?
      "Different phone refused" : "Reconnect the same phone", mayResume(job) ? "Resume the copy when you’re ready. Choose New tab → Phone Shell to start a fresh session." :
      "Use the original phone: " + job.scope.device.model + " · " + job.scope.device.serial, mayResume(job) ? "" : "warning") : ""}
      ${!running && !interrupted ? verification(job) : ""}
      <div class="job-actions actions">
        ${retry && (job.pending || job.failed || interrupted) ? button(interrupted ? "Resume copy" : "Retry remaining files", "resume-copy", {
      style: "primary", tail: "arrow", value: job.id, disabled: !mayResume(job) }) : ""}
        ${waitingForRecheck(job) ? button("Verify phone again", "connect", { style: "text", value: selectedDevice.serial }) : ""}
        ${!running ? button("Open in Finder", "finder", { style: retry ? "secondary" : "primary", glyph: "folder", value: job.id, disabled: !job.unique_saved }) : ""}
        ${button("View report", "report", { style: running ? "text" : "secondary", glyph: "file", value: job.id })}
        ${running ? button(paused ? "Unpause" : "Cancel copy", paused ? "unpause-copy" : "cancel-copy", { style: "text", value: latest(job).operation }) : ""}
        ${!running && !interrupted ? button("Start another rescue", "connect-view", { style: "text", tail: "arrow" }) : ""}</div></section></div>`;
}

let reportOffset = 0, reportJob = null, reportNonce = 0, detailPolling = false;

function report(job, section, page) {
  const human = result => ({
    copied: "Copied and saved", reused: "Checked and reused", pending: "Pending · starts from beginning", failed: "Failed",
  })[result.status] || result.status;
  const comparison = status => ({
    "source-verified": "Matched against phone", "locally-verified": "Phone comparison outside verification scope",
    "source-unavailable": "Phone comparison unavailable", "source-changed": "Source changed",
    "verification-failed": "Verification failed",
  })[status] || "—";
  const menus = [["files", "Files", totalFiles(job)], ["exclusions", "Excluded items", job.excluded],
    ["coverage", "Incomplete coverage", job.coverage]];
  const rows = section === "files" ?
    `<div class="report-scroll"><table class="report-table"><thead><tr><th>File</th><th>Copy result</th><th>Local integrity</th><th>Phone comparison</th></tr></thead>
      <tbody>${page.rows.map(file => `<tr><td>${escape(basename(file.path))}<small>${escape(file.path)} · ${size(file.size)}</small></td>
        <td>${human(file.result)}<small>${escape(file.result.detail || "")}</small></td>
        <td>${escape(file.result.local_integrity || "—")}</td><td>${comparison(file.result.comparison)}</td></tr>`).join("")}</tbody></table></div>` :
    `<ul class="review-file-list">${page.rows.map(excludedRow).join("")}</ul>`;
  return `<div class="report-summary"><strong>${job.unique_saved} unique saved · ${job.failed} failed · ${job.pending} pending · ${job.excluded} excluded</strong></div>
    ${verification(job)}
    ${actions(...menus.filter(([, , count]) => count).map(([key, label, count]) =>
      button(label + " · " + count, "report-page", { value: key + ":0", key: "report-" + key, attrs: `aria-pressed="${section === key}"` })))}
    ${rows}${pageControls(section, page.total, page.rows.length, "report-page")}
    <h3>Attempts</h3><ul class="attempt-list">${job.attempts.map(attempt =>
      `<li><strong>Attempt ${attempt.number} · ${escape(transferTitle(attempt))}</strong><small>
      ${attempt.counts.copied} copied · ${attempt.counts.reused} reused · ${attempt.counts.failed} failed · ${attempt.counts.pending} pending</small>
      ${attempt.detail ? `<small>${escape(attempt.detail)}</small>` : ""}</li>`).join("")}</ul>`;
}

async function showReportPage(job, section, offset, opening = false) {
  const nonce = ++reportNonce;
  const page = await api("/api/transfers?" + new URLSearchParams({ id: job.id, section, offset }));
  if (reportJob !== job || nonce !== reportNonce || (!opening && modal !== "report")) return;
  reportOffset = offset;
  showModal("Transfer report", job.scope.destination, report(job, section, page), "report", true);
}

const jobPath = id => "/api/transfers?compact=1&id=" + encodeURIComponent(id);

async function openJob(id) {
  cancelReview();
  route = "rescue"; step = "job"; selectedJob = id;
  render();
  const detail = await api(jobPath(id));
  if (route !== "rescue" || step !== "job" || selectedJob !== id) return;
  jobDetail = detail;
  if (!transfers.some(job => job.id === id)) transfers = [detail, ...transfers];
  renderContent();
  $("content").scrollTop = 0;
  $("content").querySelector("h1")?.focus({ preventScroll: true });
}
async function updateJobDetails() {
  if (detailPolling || route !== "rescue" || step !== "job" || !selectedJob) return;
  const id = selectedJob, summary = transfers.find(job => job.id === id);
  if (!summary || liveTransfer.has(summary.state) ||
      jobDetail?.id === id && summary.state === jobDetail.state && latest(summary).number === latest(jobDetail).number) return;
  detailPolling = true;
  try {
    const detail = await api(jobPath(id));
    if (selectedJob === id) jobDetail = detail;
  } finally {
    detailPolling = false;
  }
}
async function resumeJob(id) {
  const job = shownJob();
  if (!job || job.id !== id || !mayResume(job)) return;
  if (job.scope.mode === "mac") {
    const tab = activeMacTab();
    if (!tab) throw new Error("Open a new Mac ADB tab for the verified phone before resuming this exact pull.");
    await api("/api/transfers/resume", { id, generation: generation(), tab: tab.id });
    recordMacJob(tab.id, id);
  } else await api("/api/transfers/resume", { id, generation: generation() });
  await pollTransfers();
  renderContent();
}
const transferActions = {
  "review-categories": () => beginReview({ categories: [...draft().categories] }, "choose"),
  "review-files": () => { dismissModal(); return beginReview({ paths: [...draft().selected] }, "browse"); },
  "review-back": () => {
    cancelReview();
    if (reviewBack === "choose") navigate("rescue", "choose");
    else navigate("browse");
  },
  "view-scan": () => { if (power()) switchMode("basic"); navigate("rescue", "review"); },
  "cancel-scan": async (_value, control) => {
    const current = scanning;
    if (!current || current.state !== "running") return;
    if (!current.id) return transferActions["review-back"]();
    control.disabled = true;
    current.state = "cancelling";
    paintScan();
    try {
      await api("/api/transfers/invalidate", { review: current.id, generation: current.generation });
    } catch (error) {
      if (scanning === current) {
        current.state = "running";
        control.disabled = false;
        paintScan();
      }
      throw error;
    }
  },
  "retry-scan": () => beginReview(reviewInput, reviewBack),
  "review-page": async value => {
    const [section, raw] = value.split(":");
    const offset = Number(raw), current = review;
    if (!current || offset < 0) return;
    if (section !== "selection") {
      const page = await api("/api/preflight?" + new URLSearchParams({
        id: current.review, generation: current.generation, section, offset,
      }));
      if (review !== current) return;
      current[section] = page.rows;
    }
    reviewOffsets[section] = offset;
    renderContent();
    focusKey("manifest-" + section);
  },
  "remove-review": path => {
    const paths = reviewInput.paths?.filter(p => p !== path);
    const categories = reviewInput.categories?.filter(p => p !== path);
    if (paths?.length || categories?.length) {
      if (paths) draft().selected.delete(path);
      if (categories) draft().categories.delete(path);
      return beginReview(paths ? { paths } : { categories }, reviewBack);
    }
    if (paths) draft().selected.delete(path);
    if (categories) draft().categories.delete(path);
    return transferActions["review-back"]();
  },
  "start-copy": startCopy,
  "show-job": openJob,
  "resume-copy": resumeJob,
  "cancel-copy": id => api("/api/operation/cancel", { id }),
  "unpause-copy": id => api("/api/operation/resume", { id }),
  report: async id => {
    const nonce = ++reportNonce;
    const job = await api(jobPath(id));
    if (nonce !== reportNonce) return;
    reportJob = job;
    await showReportPage(job, "files", 0, true);
  },
  "report-page": value => {
    const [section, raw] = value.split(":");
    if (reportJob && Number(raw) >= 0) return showReportPage(reportJob, section, Number(raw));
  },
  finder: async id => {
    const job = await api(jobPath(id));
    await api("/api/transfers/reveal", { id, ...(job.scope.mode === "mac" ? { seq: 0 } : {}) });
  },
};
