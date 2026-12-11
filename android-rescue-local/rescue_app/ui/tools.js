function download(name, content) {
  const url = URL.createObjectURL(new Blob([content], { type: "text/plain;charset=utf-8" }));
  const anchor = document.createElement("a");
  anchor.href = url; anchor.download = name; anchor.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
const advanced = [
  ["apks", "App installers", "Export APKs the phone allows you to read.", "layers"],
  ["appdata", "App data", "Export data from apps that allow Android’s run-as access.", "folder"],
  ["providers", "Android exports", "Ask Android to export supported data permitted on this phone.", "folder"],
  ["metadata", "Device information", "Save phone and connection information to a case.", "phone"],
  ["bugreport", "Android bug report", "Generate a diagnostic report that may include sensitive information.", "file"],
  ["hash", "Verification report", "Generate a local hash manifest for the active case.", "check"],
  ["auto", "Comprehensive acquisition", "Run the advanced acquisition workflow with explicit export choices.", "layers"],
  ["scrcpy", "Screen control", "Use optional scrcpy to interact with the authorized phone.", "mac"],
];
function toolMenu() {
  showModal("Tools", "Advanced rescue options and workspace settings.", `<div class="tool-grid">
    ${[["advanced","Advanced acquisition","layers"], ["operations","Operations","download"], ["cases","Rescue History","history"],
      ["connection-help","Connection help","phone"], ["diagnostics","Diagnostics","file"], ["settings","Settings","tools"]]
      .map(([key, title, glyph]) => button(title, key, { glyph, style: "secondary" })).join("")}</div>`, "tools");
}
function advancedMenu() {
  showModal("Advanced acquisition", "Choose only operations suitable for the phone and its owner.",
    `<div class="tool-grid">${advanced.map(([id, label, detail, glyph]) => `<div class="tool-row">${entryIcon(glyph)}
      <div><strong>${label}</strong><p>${detail}</p></div>${button("Review", "advanced-review", { value: id, key: "tool-" + id })}</div>`).join("")}</div>`, "advanced", true);
}
function reviewAdvanced(id) {
  const item = advanced.find(row => row[0] === id);
  if (!item) return;
  const options = id === "auto" ? '<div class="category-list">' +
    [["hash", "Hash manifest"], ["apks", "App installers"], ["appdata", "Run-as app data"], ["providers", "Android exports"], ["bugreport", "Bug report"]]
      .map(([key, label]) => `<label class="category-row"><input type="checkbox" name="${key}"${key === "hash" || key === "apks" ? " checked" : ""}><span>${label}</span></label>`).join("") + "</div>" :
    id === "apks" ? '<label class="form-field"><span>Apps</span><select name="apk-mode"><option value="all">All apps</option><option value="third-party">Third-party apps</option></select></label>' : "";
  showModal(item[1], item[2], (ready() ? "" : notice("Verify the phone first", "Connect your Android phone before starting an advanced operation.", "warning")) +
    form("advanced", `<input type="hidden" name="action" value="${id}"><input type="hidden" name="generation" value="${generation()}">${options}
      <label class="ack"><input type="checkbox" name="authorize" required><span>I own this device or have explicit authorization for this operation.</span></label>`, "Start"));
}

async function operationsView() {
  const { operations: ops } = await api("/api/operations");
  const content = `<div class="transfer-list">${ops.map(op => {
    const live = ["queued", "preparing", "running", "paused", "verifying"].includes(op.state);
    return `<div class="operation-row"><strong>${escape(op.description)}</strong> ${pill(op.state)}
    ${op.error ? '<small>' + escape(op.error) + '</small>' : ""}
    ${actions(live ? button("Cancel", "op-cancel", { value: op.id, key: op.id + "cancel" }) : "",
      ["paused", "running"].includes(op.state) ? button(op.state === "paused" ? "Unpause process" : "Pause process", op.state === "paused" ? "op-resume" : "op-pause", { value: op.id, key: op.id + "pause" }) : "",
      !live && op.kind !== "reviewed-transfer" && op.progress.command && ["failed", "cancelled", "interrupted"].includes(op.state) ?
      button("Retry", "op-retry", { value: op.id, key: op.id + "retry" }) : "",
      button("Output", "op-output", { value: op.id, key: op.id + "output", style: "text" }))}</div>`;
  }).join("") || "<p>No operations yet.</p>"}</div>`;
  showModal("Operations", "Pause, cancel or inspect an independent operation.",
    actions(button("Refresh status", "refresh-operations", { style: "text" })) + content, "operations", true);
}

async function casesView() {
  const { cases } = await api("/api/cases");
  showModal("Rescue History", "Browse existing cases and their reports.", cases.map(item =>
    `<div class="operation-row"><strong>${escape(basename(item.path))}</strong> ${pill(item.status)}
      <small>${escape(item.path)} · ${item.failures} failures · ${escape(item.verification || "")}</small>
      ${actions(button("Open in Finder", "open-case", { value: item.path, key: "finder-" + item.path }),
        button("Use this case", "use-case", { value: item.path, key: "case-" + item.path }))}</div>`).join("") || "<p>No cases found in the selected destination.</p>", "cases", true);
}

function settingsView() {
  const settings = connection.settings || {};
  showModal("Settings", "Set the default output and worker limit for future copies.",
    form("settings", formField("Mac output folder", "output_dir", settings.output_dir || "~/AndroidRescue") +
      formField("Case name (optional)", "case_name", settings.case_name || "").replace(" required", "") +
      formField("Worker limit after relaunch", "max_workers", settings.max_workers || 3, "", "number") +
      formField("Existing case path (optional)", "active_case", settings.active_case || "").replace(" required", "") +
      (settings.active_case ? notice("Active case", settings.active_case) : "") +
      actions(button("Use a new case", "new-case"), button("Disconnect phone", "disconnect")), "Save settings"), "settings");
}

const toolsActions = {
  tools: toolMenu,
  advanced: advancedMenu,
  "advanced-review": reviewAdvanced,
  operations: operationsView,
  "refresh-operations": operationsView,
  cases: casesView,
  settings: settingsView,
  "op-output": async id => {
    const { operations } = await api("/api/operations");
    const op = operations.find(item => item.id === id);
    showModal("Operation output", op.description, `<pre class="operation-output">${escape(op.output_tail || "No output yet.")}</pre>`, "output", true);
  },
  "op-pause": id => changeOperation("pause", id),
  "op-resume": id => changeOperation("resume", id),
  "op-cancel": id => changeOperation("cancel", id),
  "op-retry": id => changeOperation("retry", id),
  "open-case": path => api("/api/open_case", { path }),
  "use-case": async path => { cancelReview(); await api("/api/settings", { active_case: path }); dismissModal(); await tick(); announce("Case selected for future reviews."); },
  "new-case": async () => { cancelReview(); await api("/api/settings", { active_case: "" }); await tick(); settingsView(); },
  disconnect: async () => { await api("/api/disconnect", {}); dismissModal(); await tick(); },
  diagnostics: async () => {
    const diagnostics = await api("/api/diagnostics", undefined, true);
    showModal("Diagnostics", "Review local connection and operation details.",
      actions(button("Export redacted diagnostics", "export-diagnostics")) + `<pre class="operation-output">${escape(diagnostics)}</pre>`, "diagnostics", true);
  },
  "export-diagnostics": async () => download("android-rescue-diagnostics.txt", await api("/api/diagnostics/export", undefined, true)),
  destination: () => showModal("Change destination", "Choose a Mac folder for the reviewed copy.",
    form("destination", formField("Mac output folder", "output_dir", draft().destination || connection.settings?.output_dir || "~/AndroidRescue"), "Review new destination")),
};
async function changeOperation(action, id) {
  await api("/api/operation/" + action, { id });
  await tick();
  await operationsView();
}
const toolForms = {
  settings: async values => {
    const maxWorkers = Number(values.max_workers);
    if (!Number.isInteger(maxWorkers) || maxWorkers < 1) throw new Error("Choose a positive worker limit.");
    cancelReview();
    await api("/api/settings", { ...values, max_workers: maxWorkers });
    dismissModal();
    await tick();
  },
  destination: async ({ output_dir }) => {
    const input = reviewInput;
    cancelReview();
    draft().destination = output_dir;
    dismissModal();
    await beginReview(input, reviewBack);
  },
  advanced: async values => {
    if (values.authorize !== "on" || !ready() || Number(values.generation) !== generation()) throw new Error("Verify and authorize the intended phone again.");
    const action = values.action, extra = [];
    if (action === "auto") {
      if (!values.hash) extra.push("--no-hash");
      if (!values.apks) extra.push("--apk-mode", "none");
      if (!values.appdata) extra.push("--no-debuggable-data");
      if (!values.providers) extra.push("--no-providers");
      if (!values.bugreport) extra.push("--no-bugreport");
    }
    if (action === "apks" && values["apk-mode"]) extra.push("--apk-mode", values["apk-mode"]);
    if (action === "scrcpy") await api("/api/scrcpy", {});
    else await api("/api/worker", { action, extra });
    dismissModal();
    await tick();
    await operationsView();
  },
};

const appActions = { ...workspaceActions, ...filesActions, ...catalogActions, ...transferActions, ...terminalActions, ...toolsActions };
const formActions = { ...connectionForms, ...fileForms, ...terminalForms, ...toolForms };
function actionFor(action) { return appActions[action]; }
$("brand-mark").innerHTML = icon("rescue");
render();
tick();
setInterval(tick, 750);
pollTransfers();
setInterval(pollTransfers, 750);
