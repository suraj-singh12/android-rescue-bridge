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
const shownJob = () => jobDetail?.id === selectedJob && jobDetail || transfers.find(job => job.id === selectedJob);
const samePhone = job => ready() && identityKey(job.scope.identity) === selectedIdentity;
const attemptProcess = job => connection.operations?.find(op => op.id === latest(job).operation);
const waitingForRecheck = job => job.state === "interrupted" && samePhone(job) &&
  attemptProcess(job)?.connection_generation === generation();
const mayResume = job => samePhone(job) && !waitingForRecheck(job);

function cancelReview() {
  ++reviewRequest;
  acknowledged = false;
  if (!review) return;
  const { review: token, generation: bound, scope } = review;
  review = null;
  api("/api/transfers/invalidate", { review: token, generation: bound, ...(scope.tab ? {tab: scope.tab} : {}) }).catch(() => {});
}

async function beginReview(selection, back) {
  cancelReview();
  const request = reviewRequest, bound = generation();
  reviewBack = back;
  reviewInput = selection;
  route = "rescue"; step = "review";
  render();
  try {
    const destination = draft().destination;
    const candidate = await api("/api/transfers/review", { ...selection, generation: bound, ...(destination ? { destination } : {}) });
    if (request !== reviewRequest || bound !== generation()) {
      await api("/api/transfers/invalidate", { review: candidate.review, generation: bound });
      return;
    }
    review = candidate;
    render();
    $("content").querySelector("h1")?.focus({ preventScroll: true });
  } catch (error) {
    if (request === reviewRequest) {
      step = back === "choose" ? "choose" : "connect";
      if (back === "browse") route = "browse";
      render();
      fail(error);
    }
  }
}

const excludeLabel = reason => ({
  "permission-denied": "Permission denied", "unsafe-symlink": "Unsafe link", "directory-symlink": "Linked folder",
  "outside-readable-roots": "Outside readable storage", "no-readable-roots": "No readable storage",
  "no-category-matches": "No category matches", "enumeration-incomplete": "Incomplete folder listing",
  "exact-file-required": "Choose one exact file", "not-regular": "Not a regular file", "unsafe-canonical-path": "Path couldn’t be verified",
  empty: "Empty folder", missing: "Path not found", truncated: "Selection list truncated", unverified: "Couldn’t verify",
})[reason] || reason;

function exclusionsView(scope, expanded = false) {
  if (!scope.exclusions.length) return "";
  return `<details class="review-exclusions" data-keep-open="exclusions"${expanded ? " open" : ""}>
    <summary data-key="review-exclusions">${scope.exclusions.length} ${scope.exclusions.length === 1 ? "item won’t" : "items won’t"} copy</summary>
    <ul>${scope.exclusions.map(item => `<li><strong>${escape(excludeLabel(item.reason))}</strong><span>${escape(item.path)}${item.detail ? " · " + escape(item.detail) : ""}</span></li>`).join("")}</ul></details>`;
}

function reviewPanels(value, isMac) {
  const { scope, files } = value;
  const rows = scope.paths.length ? scope.paths : scope.categories;
  const picked = rows.map(path => {
    const item = files.find(row => row.path === path || row.requested_path === path);
    return `<div class="review-item">${entryIcon(item ? "file" : "folder")}<div>
      <strong>${escape(basename(path))}</strong><span class="item-path">${escape(path)}</span>
      <small>${item ? size(item.size) : "See the exact file list below"}</small></div>
      ${isMac ? "" : iconButton("Remove " + basename(path), "remove-review", "close", { value: path, key: "remove-review-" + path })}</div>`;
  }).join("");
  const total = `${countText(files.length)} · ${size(scope.known_bytes)} known size${scope.unknown_sizes ? " · " + scope.unknown_sizes + " unknown" : ""}`;
  return `<div class="review-grid">
    <section class="panel review-source"><div class="panel-heading"><div><h2>From your phone</h2><p>${escape(scope.device.model + " · " + scope.device.serial)}</p></div>${entryIcon("phone")}</div>
      <div class="review-items">${picked}</div><div class="panel-foot"><strong>${total}</strong></div>
      <details class="review-exclusions" data-keep-open="manifest"${isMac ? "" : " open"}><summary data-key="manifest">${countText(files.length)} in the exact list</summary><ul>
      ${files.map(file => `<li><strong>${escape(basename(file.path))}</strong><span>${escape(file.path)} · ${size(file.size)}</span></li>`).join("")}</ul></details>
      ${exclusionsView(scope, !isMac || !files.length)}</section>
    <section class="panel review-destination"><div class="panel-heading"><div><h2>To your Mac</h2><p>${isMac ? "Exact file destination" : "Rescue destination"}</p></div>${entryIcon("mac")}</div>
      <div class="destination-body"><div class="destination-path"><strong>${escape(basename(scope.destination))}</strong><code>${escape(scope.destination)}${isMac && files.length ? "/" + escape(files[0].local_rel) : ""}</code></div>
      ${isMac ? "" : button("Change destination", "destination", { style: "text", tail: "chevron" })}</div></section></div>
    ${scope.partial ? notice("Some folders couldn’t be fully checked", "Only the files in this exact list can be copied.", "warning") : ""}
    `;
}
function reviewAck(files) {
  return `<label class="ack"><input type="checkbox" id="review-ack" data-key="review-ack"${acknowledged ? " checked" : ""}
    ${!ready() || !files.length ? " disabled" : ""}><span>I own this phone or have permission to copy these files.</span></label>`;
}

function reviewView() {
  const title = intro(reviewTitle, "Confirm what will be copied and where it will go on your Mac.");
  return `<div class="page review-page"><section class="review-sheet">
    <div class="rescue-scroll" role="region" aria-label="Review details" tabindex="0" data-rescue-scroll="review">
      ${steps(2)}<div class="review-heading">${title}</div>
      ${review ? reviewPanels(review, false) + reviewAck(review.files) : notice("Checking your selection…", "Looking up the exact files and destination on the verified phone.")}
    </div>
    <div class="page-actions review-confirm">${button("Cancel", "review-back", { glyph: "back" })}
      ${button("Start copy", "start-copy", { style: "primary", tail: "arrow", disabled: !ready() || !acknowledged || !review?.files.length })}</div></section></div>`;
}

function macReview(value) {
  cancelReview();
  review = value;
  showModal(reviewTitle, "Confirm this exact file and its Mac directory.", reviewPanels(value, true) + reviewAck(value.files) +
    `<div class="dialog-actions">${button("Back to Mac ADB", "close-dialog")}${button("Start copy", "start-copy", { style: "primary", tail: "arrow", disabled: true })}</div>`, "mac-review", true);
}
document.addEventListener("change", event => {
  if (event.target.id !== "review-ack") return;
  acknowledged = event.target.checked && ready() && review?.generation === generation();
  const start = $("dialog").open ? $("dialog").querySelector('[data-act="start-copy"]') : $("content").querySelector('[data-act="start-copy"]');
  if (start) start.disabled = !acknowledged || !review.files.length;
});

async function startCopy(_value, control) {
  const value = review;
  if (!value || !acknowledged || value.generation !== generation()) return;
  acknowledged = false;
  control.disabled = true;
  try {
    const tab = value.scope.tab;
    const accepted = await api("/api/transfers/start", { review: value.review, generation: value.generation,
      acknowledged: true, ...(tab ? { tab } : {}) });
    review = null;
    if (tab) {
      dismissModal(false);
      recordMacJob(tab, accepted.id);
      $("direct-command").focus();
    } else {
      if (reviewInput?.paths?.every(path => draft().selected.has(path))) {
        for (const path of reviewInput.paths) draft().selected.delete(path);
      }
      if (reviewInput?.categories) draft().categories.clear();
      await openJob(accepted.id);
    }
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
  if (!job.files) return "";
  const outcomes = job.files.map(file => file.result);
  const count = status => outcomes.filter(result => result.comparison === status).length;
  const labels = [["Checked on this Mac", outcomes.filter(result => result.local_integrity === "verified").length],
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

function report(job) {
  const human = result => ({
    copied: "Copied and saved", reused: "Checked and reused", pending: "Pending · starts from beginning", failed: "Failed",
  })[result.status] || result.status;
  const comparison = status => ({
    "source-verified": "Matched against phone", "locally-verified": "Phone comparison outside verification scope",
    "source-unavailable": "Phone comparison unavailable", "source-changed": "Source changed",
    "verification-failed": "Verification failed",
  })[status] || "—";
  return `<div class="report-summary"><strong>${job.unique_saved} unique saved · ${job.failed} failed · ${job.pending} pending · ${job.excluded} excluded</strong></div>
    ${verification(job)}<div class="report-scroll"><table class="report-table"><thead><tr><th>File</th><th>Copy result</th><th>Local integrity</th><th>Phone comparison</th></tr></thead>
    <tbody>${job.files.map(file => `<tr><td>${escape(basename(file.path))}<small>${escape(file.path)} · ${size(file.size)}</small></td>
      <td>${human(file.result)}<small>${escape(file.result.detail || "")}</small></td>
      <td>${escape(file.result.local_integrity || "—")}</td><td>${comparison(file.result.comparison)}</td></tr>`).join("")}</tbody></table></div>
    ${exclusionsView(job.scope)}<h3>Attempts</h3><ul class="attempt-list">${job.attempts.map(attempt =>
      `<li><strong>Attempt ${attempt.number} · ${escape(transferTitle(attempt))}</strong><small>
      ${attempt.counts.copied} copied · ${attempt.counts.reused} reused · ${attempt.counts.failed} failed · ${attempt.counts.pending} pending</small>
      ${attempt.detail ? `<small>${escape(attempt.detail)}</small>` : ""}</li>`).join("")}</ul>`;
}

async function openJob(id) {
  cancelReview();
  route = "rescue"; step = "job"; selectedJob = id;
  jobDetail = await api("/api/transfers?id=" + encodeURIComponent(id));
  render(); $("content").scrollTop = 0;
  $("content").querySelector("h1")?.focus({ preventScroll: true });
}
async function updateJobDetails() {
  if (route !== "rescue" || step !== "job" || !selectedJob) return;
  const id = selectedJob;
  const summary = transfers.find(job => job.id === id);
  if (summary && jobDetail?.id === id && !liveTransfer.has(summary.state) &&
      summary.state === jobDetail.state && latest(summary).number === latest(jobDetail).number) return;
  const detail = await api("/api/transfers?id=" + encodeURIComponent(id));
  if (selectedJob === id) jobDetail = detail;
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
  jobDetail = await api("/api/transfers?id=" + encodeURIComponent(id));
  render();
}
const transferActions = {
  "review-categories": () => beginReview({ categories: [...draft().categories] }, "choose"),
  "review-files": () => { dismissModal(); return beginReview({ paths: [...draft().selected] }, "browse"); },
  "review-back": () => reviewBack === "choose" ? navigate("rescue", "choose") : navigate("browse"),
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
    const job = await api("/api/transfers?id=" + encodeURIComponent(id));
    showModal("Transfer report", job.scope.destination, report(job), "report", true);
  },
  finder: async id => {
    const job = await api("/api/transfers?id=" + encodeURIComponent(id));
    if (job.scope.mode === "case") await api("/api/transfers/reveal", { id });
    else await api("/api/transfers/reveal", { id, seq: job.files.find(file => ["copied", "reused"].includes(file.result.status)).seq });
  },
};
