const liveTransfer = new Set(["queued", "preparing", "copying", "checking"]);
const recoverableTransfer = new Set(["interrupted", "partial", "failed", "cancelled"]);
let review = null, reviewInput = null, reviewBack = "browse", startingReview = null, reviewRequest = 0;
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

let scanning = null, partialAccepted = false;
const reviewOffsets = { files: 0, exclusions: 0, coverage: 0, selection: 0 };
const reviewing = () => !power() && route === "rescue" && step === "review";
const fileCount = value => value?.file_count ?? value?.files?.length ?? 0;

function cancelReview() {
  ++reviewRequest;
  partialAccepted = false;
  const token = review?.review || scanning?.id;
  const bound = review?.generation ?? scanning?.generation;
  review = scanning = null;
  if (token) api("/api/transfers/invalidate", { review: token, generation: bound }).catch(() => {});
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
  const visible = (scanning || review) && !reviewing();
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
  "scan-stopped": "Scan stopped", "source-changed": "Changed since discovery",
})[reason] || reason;

function pageControls(key, total, length, act = "review-page", offset = reviewOffsets[key]) {
  if (total <= 50) return "";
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
function reviewPanels(value) {
  const { scope, files } = value;
  const count = fileCount(value), exclusions = value.exclusions || scope.exclusions || [];
  const coverage = value.coverage || scope.coverage || [];
  const exclusionsTotal = value.exclusion_count ?? exclusions.length;
  const coverageTotal = value.coverage_count ?? coverage.length;
  const rows = scope.catalog_selection ? [] : scope.paths.length ? scope.paths : scope.categories;
  const selected = rows.slice(reviewOffsets.selection, reviewOffsets.selection + 50);
  const picked = selected.map(path => {
    const item = files.find(row => row.path === path || row.requested_path === path);
    return `<div class="review-item">${entryIcon(item ? "file" : "folder")}<div>
      <strong>${escape(basename(path))}</strong><span class="item-path">${escape(path)}</span>
      <small>${item ? size(item.size) : "See the exact file list below"}</small></div>
      ${iconButton("Remove " + basename(path), "remove-review", "close", { value: path, key: "remove-review-" + path })}</div>`;
  }).join("");
  const total = `${countText(count)} · ${size(scope.known_bytes)} known size${scope.unknown_sizes ? " · " + scope.unknown_sizes + " unknown" : ""}`;
  return `<div class="review-grid">
    <section class="panel review-source"><div class="panel-heading"><div><h2>From your phone</h2><p>${escape(scope.device.model + " · " + scope.device.serial)}</p></div>${entryIcon("phone")}</div>
      <div class="review-items">${picked}</div>${pageControls("selection", rows.length, selected.length)}<div class="panel-foot"><strong>${total}</strong></div>
      ${disclosure("files", countText(count) + " in the exact list", files, count, file =>
        `<li class="manifest-file">${entryIcon("file")}<div><strong>${escape(basename(file.path))}</strong><span>${escape(file.path)} · ${size(file.size)}</span></div></li>`, true)}
      ${disclosure("exclusions", `${exclusionsTotal} ${exclusionsTotal === 1 ? "item won’t" : "items won’t"} copy`,
        exclusions, exclusionsTotal, excludedRow, !count)}</section>
    <section class="panel review-destination"><div class="panel-heading"><div><h2>To your Mac</h2><p>Rescue destination</p></div>${entryIcon("mac")}</div>
      <div class="destination-body"><div class="destination-path"><strong>${escape(basename(scope.destination))}</strong><code>${escape(scope.destination)}</code></div>
      ${button("Change destination", "destination", { style: "text", tail: "chevron" })}</div></section></div>
    ${scope.partial ? `<section class="review-coverage">
      ${notice("Some folders couldn’t be fully checked", "Unknown files may remain. Only the files in this exact list can be copied.", "warning")}
      ${disclosure("coverage", "What couldn’t be checked", coverage, coverageTotal, excludedRow)}
      </section>` : ""}`;
}
function reviewCoverageConsent(value) {
  if (!value.scope.partial) return "";
  const disabled = !ready() || !fileCount(value) || startingReview === value;
  return `<div class="review-authorization">
    <label class="ack"><input type="checkbox" id="review-partial" data-key="review-partial"${partialAccepted ? " checked" : ""}
      ${disabled ? " disabled" : ""}><span>I accept the incomplete scan and want to copy only the listed files.</span></label>
    </div>`;
}
const canStart = () => ready() && fileCount(review) && review.generation === generation() &&
  startingReview !== review && (!review.scope.partial || partialAccepted);

function reviewView() {
  const title = intro(reviewTitle, "Confirm what will be copied and where it will go on your Mac.");
  const scanningNow = scanning?.state === "running" || scanning?.state === "cancelling";
  const back = scanningNow ? button("Cancel scan", "cancel-scan", { glyph: "back", disabled: scanning.state === "cancelling" }) :
    button("Cancel", "review-back", { glyph: "back" });
  return `<div class="page review-page"><section class="review-sheet">
    <div class="rescue-scroll" role="region" aria-label="Review details" tabindex="0" data-rescue-scroll="review">
      ${steps(3)}<div class="review-heading">${title}</div>
      ${review ? reviewPanels(review) + reviewCoverageConsent(review) : scanPanel()}
    </div>
    <div class="page-actions review-confirm">${back}
      ${button("Start copy", "start-copy", { style: "primary", tail: "arrow", disabled: !canStart() })}</div></section></div>`;
}

document.addEventListener("change", event => {
  const { id, checked } = event.target;
  if (id !== "review-partial") return;
  partialAccepted = checked && ready() && review?.generation === generation();
  const start = $("content").querySelector('[data-act="start-copy"]');
  if (start) start.disabled = !canStart();
});

async function startCopy(_value, control) {
  const value = review;
  if (!canStart()) return;
  startingReview = value;
  control.disabled = true;
  try {
    const accepted = await api("/api/transfers/start", { review: value.review, generation: value.generation,
      accept_partial: partialAccepted });
    if (review !== value) {
      await pollTransfers();
      return;
    }
    review = null;
    if (reviewInput?.paths?.every(path => draft().selected.has(path))) {
      for (const path of reviewInput.paths) draft().selected.delete(path);
    }
    if (reviewInput?.catalog) {
      retireCatalog();
      draft().categories.clear();
    }
    await openJob(accepted.id);
    await pollTransfers();
    await tick();
  } finally {
    if (startingReview === value) startingReview = null;
    if (review === value) render();
  }
}

const jobTime = job => latest(job).ended || latest(job).started || job.created || 0;
const opTime = op => op.ended_at || op.started_at || op.created_at || 0;
// One banner: live work first, otherwise the newest outcome. A dismissed outcome stays dismissed;
// a new attempt or a new state has a new key and is shown again.
function stripItem() {
  const job = activeJob(), op = sends[0];
  const liveJob = job && liveTransfer.has(job.state), liveOp = op && activeStates.has(op.state);
  const forJob = job && { job, live: liveJob, key: `t:${job.id}:${latest(job).number}:${job.state}` };
  const forOp = op && { op, live: liveOp, key: `o:${op.id}:${op.state}` };
  if (liveJob || liveOp) return liveJob ? forJob : forOp;
  // A dismissed outcome must not hide the other kind of result behind it.
  const [first, second] = [forJob, forOp].filter(item => item && !dismissedOutcomes.has(item.key));
  if (!second) return first || null;
  return job.state === "interrupted" || jobTime(job) >= opTime(op) ? forJob : forOp;
}
function activeStrip() {
  const item = stripItem();
  if (!item || !item.live && dismissedOutcomes.has(item.key)) return "";
  const { job, op, live } = item;
  if (job && route === "rescue" && step === "job" && selectedJob === job.id) return "";
  if (op && route === "share" && share.stage === "job" && share.op === op.id) return "";
  const warning = job ? recoverableTransfer.has(job.state) : !live && op.state !== "completed";
  const title = job ? transferTitle(job) : sendTitle(op);
  const detail = job ? `${job.scope.device.model} · ${job.unique_saved} of ${totalFiles(job)} saved` :
    [op.device, sendCount(op)].filter(Boolean).join(" · ");
  const total = job ? totalFiles(job) : op.result?.total_categories || 0, value = job ? job.unique_saved : op.result?.completed_categories || 0;
  const view = job ? button(live || job.state === "interrupted" ? "View copy" : "View result", "show-job", { style: "text", tail: "chevron", value: job.id }) :
    button(live ? "View progress" : "View result", op.kind === "send" ? "share-show" : "activity-results", { style: "text", tail: "chevron", value: op.id, key: "strip-view" });
  return `<div class="active-strip ${warning ? "strip-warning" : ""}">
    <span class="strip-icon">${icon(warning ? "alert" : live ? (job ? "download" : "up") : "check")}</span>
    <div class="strip-copy"><strong>${escape(title)}</strong><span>${escape(detail)}</span></div>
    ${live ? `<progress aria-label="${job ? "Files saved" : "Items finished"}" max="${Math.max(total, 1)}" value="${value}"></progress>` : ""}
    ${view}${live ? "" : iconButton("Dismiss this result", "dismiss-strip", "close", { value: item.key, key: "dismiss-strip" })}</div>`;
}

function sendRow(op) {
  const live = activeStates.has(op.state), left = op.retry;
  return `<div class="history-row">${entryIcon(op.kind === "send" ? "phone" : "layers")}<div><strong>${escape((op.device || "Phone") + " · " + op.description)}</strong>
      <small>${escape(op.phone || op.scope.join(", "))}</small></div>
    <div>${pill(sendTitle(op), op.state === "completed" ? "green" : live ? "" : "amber")}
      <small>${escape([sendCount(op), (op.attempt || 1) > 1 ? "attempt " + op.attempt : ""].filter(Boolean).join(" · "))}</small></div>
    ${actions(left ? button("Retry remaining", "activity-retry", { style: "text", value: op.id, key: "send-retry-" + op.id, disabled: left !== "ready",
        attrs: left === "ready" ? "" : 'title="Reconnect the same phone first"' }) : "",
      button("View details", "activity-results", { style: "text", value: op.id, key: "send-" + op.id }))}</div>`;
}
function historyView() {
  return `<div class="page">${intro("Transfers", "Copies to this Mac, sends to your phone and their results.")}
    <div class="history-heading"><h2>Copied to this Mac</h2></div>
    <section class="panel history-panel" aria-label="Copied to this Mac">${transfers.length ? transfers.map(job =>
      `<div class="history-row">${entryIcon("folder")}<div><strong>${escape(job.scope.device.model)} ${job.scope.mode === "mac" ? "· Mac ADB pull" : "Rescue"}</strong><small>${escape(job.scope.destination)}</small></div>
        <div>${pill(transferTitle(job), job.state === "complete" ? "green" : recoverableTransfer.has(job.state) ? "amber" : "")}
        <small>${job.unique_saved} of ${totalFiles(job)} saved · ${latest(job).number} ${latest(job).number === 1 ? "attempt" : "attempts"}</small></div>
        ${actions(button("View details", "show-job", { style: "text", value: job.id, key: "details-" + job.id }),
          button("View report", "report", { glyph: "file", value: job.id, key: "report-" + job.id }))}</div>`).join("") :
      `<div class="empty-state"><span class="feature-icon">${icon("history")}</span><h2>No rescues yet</h2><p>Rescues appear here when you start copying.</p>
        ${button("Go to Rescue", "connect-view", { tail: "arrow" })}</div>`}</section>
    <div class="history-heading"><h2>Sent to your phone</h2>${button("All activity", "operations", { style: "text", tail: "chevron" })}</div>
    <section class="panel history-panel" aria-label="Sent to your phone">${sends.length ? sends.map(sendRow).join("") :
      `<p class="history-empty">Files you send and apps you install appear here.${ready() ? "" : " Connect a phone to begin."}</p>`}</section></div>`;
}

function verification(job) {
  if (!job.verification) return "";
  const count = status => job.verification[status] || 0;
  const labels = [["Checked on this Mac", count("verified")],
    ["Matched against phone", count("source-verified")],
    ["Phone comparison unavailable", count("source-unavailable") + count("locally-verified")],
    ["Source changed", count("source-changed")], ["Verification failed", count("verification-failed")]];
  return `<section class="verification-summary" aria-label="Verification"><h2>Verification</h2><dl>
    ${labels.filter(([, total], i) => i < 3 || total).map(([label, total]) => `<div><dt>${label}</dt><dd>${total}</dd></div>`).join("")}</dl></section>`;
}

function jobView(job) {
  if (!job) return `<div class="page">${intro("Opening transfer…", "")}</div>`;
  const running = liveTransfer.has(job.state), retry = recoverableTransfer.has(job.state);
  const interrupted = job.state === "interrupted";
  const description = interrupted ? `${countText(job.unique_saved)} saved. ${countText(job.pending + job.failed)} remaining. Incomplete files restart from the beginning.` :
    running ? job.state === "checking" ? "Checking local integrity and which files could be compared with the phone." :
      "You can browse files or use Terminal while this selection copies to your Mac." :
      job.unique_saved ? "Your files are available in the destination below." : latest(job).detail || "This attempt left no saved files.";
  const paused = attemptProcess(job)?.state === "paused";
  const display = paused ? "Copy paused" : transferTitle(job);
  const metrics = [["Saved", job.unique_saved], ["Pending", job.pending], ["Failed", job.failed], ["Excluded", job.excluded]];
  return `<div class="page job-page">${steps(running && job.state !== "checking" || interrupted ? 4 : 5)}
    <section class="panel job-card${retry ? " attention-job" : ""}">
      ${intro(display, description, retry ? "alert" : running ? "download" : "check")}
      <div class="job-facts"><div>${icon("phone")}<span><small>Source phone</small><strong>${escape(job.scope.device.model + " · " + job.scope.device.serial)}</strong></span></div>
        <div>${icon("mac")}<span><small>Mac destination</small><strong>${escape(job.scope.destination)}</strong></span></div></div>
      ${running ? `<div class="job-progress"><div><strong>${paused ? "Paused by operator" : job.state === "checking" ? "Checking file evidence" : "Saving files"}</strong>
        <span>${job.unique_saved} of ${totalFiles(job)} saved</span></div><progress aria-label="Files saved" value="${job.unique_saved}" max="${Math.max(1,totalFiles(job))}"></progress></div>` : ""}
      <div class="metrics${metrics.length === 5 ? " completion-metrics" : ""}">${metrics.map(([label, count]) => `<div><strong>${count}</strong><span>${label}</span></div>`).join("")}</div>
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

let reportJob = null, reportNonce = 0, detailPolling = false;
const phoneComparison = status => ({
  "source-verified": "Matched against phone", "locally-verified": "Phone comparison outside verification scope",
  "source-unavailable": "Phone comparison unavailable", "source-changed": "Source changed",
  "verification-failed": "Phone comparison failed",
})[status] || "Phone comparison not recorded";
const copyStatus = status => ({ copied: "Saved", reused: "Reused", pending: "Pending", failed: "Failed" })[status] || status;

function reportFile(file, job, historical) {
  const outcome = file.result, name = basename(outcome.local_rel || file.path);
  const saved = ["copied", "reused"].includes(outcome.status);
  const fileType = /\.(jpg|jpeg|png|heic|webp|gif)$/i.test(name) ? "image" :
    /\.(mp3|m4a|wav|ogg|flac)$/i.test(name) ? "music" : "file";
  const local = outcome.local_rel ? job.scope.destination + "/" + outcome.local_rel : "";
  const evidence = (label, value) => value ? `<dt>${escape(label)}</dt><dd>${escape(value)}</dd>` : "";
  return `<li><details class="report-file">
    <summary>${entryIcon(fileType)}<span class="report-name"><strong>${escape(name)}</strong>
      <small>${saved ? size(outcome.receipt?.size ?? file.size) :
        escape(outcome.detail || (outcome.status === "pending" ? "Waiting to copy" : "See file details"))}</small></span>
      ${pill(copyStatus(outcome.status), saved ? "green" : "amber")}${icon("down")}</summary>
    <div class="report-file-detail"><dl class="report-evidence">
      ${evidence("Phone path", file.path)}
      ${file.requested_path !== file.path ? evidence("Requested path", file.requested_path) : ""}
      ${evidence("Saved to", local)}
      ${evidence("Local integrity", outcome.local_integrity === "verified" ? "Size and SHA-256 checked" : outcome.local_integrity)}
      ${evidence("Phone comparison", phoneComparison(outcome.comparison))}
      ${evidence("Saved SHA-256", outcome.receipt?.sha256)}
      ${evidence("Phone SHA-256", outcome.remote_sha256)}
      ${evidence("SHA-256 at review", file.review_sha256)}
      ${evidence("Details", outcome.detail)}
    </dl>
    <details class="report-diagnostics"><summary>Recorded evidence</summary>
      <pre>${escape(JSON.stringify(file, null, 2))}</pre></details>
    ${saved && !historical ? button("Show file in Finder", "find-report-file", { value: file.seq, style: "text", glyph: "folder", key: "reveal-" + file.seq }) : ""}
    </div></details></li>`;
}

function report(job, section, page, attempt) {
  const sections = [["files", "All files", totalFiles(job)], ["saved", "Saved", job.unique_saved],
    ["failed", "Failed", job.failed], ["pending", "Pending", job.pending], ["exclusions", "Excluded", job.excluded],
    ["coverage", "Incomplete locations", job.coverage]];
  const details = section === "coverage" || section === "exclusions";
  const active = section === "attempt" ? "attempt-" + attempt : section;
  const status = job.state === "interrupted" ? "Copy interrupted" :
    job.state === "failed" && job.unique_saved ? "Attempt failed" : transferTitle(job);
  return `<section class="report-summary"><div class="report-result">
      ${pill(status, job.state === "complete" ? "green" : recoverableTransfer.has(job.state) ? "amber" : "")}
      <h3>${countText(job.unique_saved)} saved</h3>
      <p>${job.failed} failed · ${job.pending} pending · ${job.excluded} excluded</p>
    </div><div class="report-destination"><span>Destination</span><code>${escape(job.scope.destination)}</code></div></section>
    ${job.coverage ? notice("Some locations couldn’t be fully checked", "Other files may exist outside the reviewed list.", "warning") : ""}
    <div class="report-filters" role="group" aria-label="Filter transfer results">${sections.filter(([key, , count]) => count || key === "files")
      .map(([key, label, count]) => button(label + " · " + count, "report-page", {
        value: key + ":0", key: "report-" + key, attrs: `aria-pressed="${section === key}"`,
      })).join("")}</div>
    <div class="report-page" tabindex="-1" data-key="report-list" aria-label="Transfer entries">
      ${section === "attempt" ? `<h3>Files recorded in attempt ${attempt}</h3>` : ""}
      ${page.rows.length ? `<ul class="${details ? "review-file-list" : "report-files"}">${page.rows
        .map(file => details ? excludedRow(file) : reportFile(file, job, section === "attempt")).join("")}</ul>` : "<p>No files recorded in this view.</p>"}
      ${pageControls(active, page.total, page.rows.length, "report-page", page.offset)}</div>
    <details class="report-history" data-keep-open="report-history"${section === "attempt" ? " open" : ""}>
      <summary>Attempt history · ${job.attempts.length}</summary>
      <ul class="attempt-list">${job.attempts.map(attempt => `<li>
        <strong>Attempt ${attempt.number} · ${escape(transferTitle(attempt))}</strong>
        <small>${attempt.counts.copied} copied · ${attempt.counts.reused} reused · ${attempt.counts.failed} failed · ${attempt.counts.pending} pending</small>
        ${attempt.detail ? `<small>${escape(attempt.detail)}</small>` : ""}
        ${button("View attempt files", "report-page", { value: "attempt-" + attempt.number + ":0",
          key: "report-attempt-" + attempt.number, style: "text" })}</li>`).join("")}</ul>
    </details>
    <details class="report-history"><summary>How results are counted</summary>
      <p>Saved counts each currently saved file once, including copies reused after a receipt check.
      Local integrity and phone comparison are recorded separately.</p>${verification(job)}</details>`;
}

async function showReportPage(job, section, offset, trigger = null) {
  const nonce = ++reportNonce;
  const attempt = section.startsWith("attempt-") ? Number(section.slice(8)) : null;
  const group = attempt ? "attempt" : section;
  const page = await api("/api/transfers?" + new URLSearchParams({
    id: job.id, section: group, offset, ...(attempt ? { attempt } : {}),
  }));
  if (reportJob !== job || nonce !== reportNonce || (!trigger && modal !== "report")) return;
  const key = document.activeElement?.dataset.key;
  const scroll = $("dialog").querySelector(".dialog-body")?.scrollTop || 0;
  showModal("Transfer report", job.scope.device.model, report(job, group, page, attempt), "report", true,
    actions(button("Open in Finder", "finder", { style: "primary", glyph: "folder", value: job.id, disabled: !job.unique_saved })));
  if (trigger) modalReturn = trigger;
  else {
    $("dialog").querySelector(".dialog-body").scrollTop = scroll;
    if (!focusKey(key)) focusKey("report-list");
  }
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
  "review-files": () => { dismissModal(); return beginReview({ paths: [...draft().selected.keys()] }, step === "selected" ? "selected" : "browse"); },
  "review-back": () => {
    cancelReview();
    if (reviewBack === "catalog") navigate("rescue", "catalog");
    else if (reviewBack === "selected" && draft().selected.size) navigate("browse", "selected");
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
  report: async (id, control) => {
    const nonce = ++reportNonce;
    const job = await api(jobPath(id));
    if (nonce !== reportNonce) return;
    reportJob = job;
    await showReportPage(job, "files", 0, control);
  },
  "report-page": value => {
    const [section, raw] = value.split(":");
    if (reportJob && Number(raw) >= 0) return showReportPage(reportJob, section, Number(raw));
  },
  "find-report-file": seq => {
    if (reportJob) return api("/api/transfers/reveal", { id: reportJob.id, seq: Number(seq) });
  },
  finder: async id => {
    const job = await api(jobPath(id));
    await api("/api/transfers/reveal", { id, ...(job.scope.mode === "mac" ? { seq: 0 } : {}) });
  },
};
