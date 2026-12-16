// Selection stays in the dialog. The server owns the immutable review.
function outboundForm(action) {
  const send = action === "send", title = send ? "Send to phone" : "Install apps";
  if (!ready()) return panel(title, "", "outbound", notice("No verified phone", "Connect and select your phone first."));
  const folder = route === "browse" && draft().path || "/sdcard/Download";
  panel(title, send ? "Send to shared storage without replacing existing files." :
    "Choose trusted APK files. Existing apps won’t be replaced. Android may ask for approval.", "outbound",
    form("outbound", `<input type="hidden" name="action" value="${action}">
      <input type="hidden" name="generation" value="${generation()}">
      ${connection.finder ? actions(button("Choose files…", "local-picker", { value: "file" }),
        send ? button("Choose folders…", "local-picker", { value: "folder" }) : "") : ""}
      <label class="form-field"><span>Mac paths · one per line</span>
        <textarea id="local-paths" name="paths" rows="4" spellcheck="false" required placeholder="/Users/…"></textarea></label>
      ${send ? formField("Phone folder", "phone", folder) + button("Browse phone", "phone-folders", { value: "/sdcard" }) +
        '<div id="phone-folders" class="tools-list" aria-live="polite"></div>' :
        '<label class="ack"><input type="checkbox" name="split"><span>Install together as one base and split APK set</span></label>'}`,
      send ? "Review transfer" : "Review installation"));
}

function outboundReview(review) {
  const send = review.action === "send";
  panel(send ? "Review transfer" : "Review installation", send ?
    "Existing files will be skipped with a conflict. Retry starts incomplete files from the beginning." :
    "Install only apps you trust. No replacement or automatic permission grants.", "advanced-review",
    form("advanced-start", `<input type="hidden" name="review" value="${escape(review.review)}">
      ${information({ Phone: review.device.Model, Selection: (send ? review.labels[0] : countText(review.selection.length)) + " · " + size(review.total),
        ...(send ? { Destination: review.phone } : { Applications: review.labels.join(", ") }) })}
      <section class="reviewed-scope"><h3>${send ? "Mac → phone" : "Selected APKs"}</h3>
      <ul>${review.selection.map(line => "<li>" + escape(line) + "</li>").join("")}</ul></section>`,
    send ? "Send to phone" : "Install apps"));
}

const outboundActions = {
  send: () => outboundForm("send"),
  install: () => outboundForm("install"),
  "local-picker": async kind => {
    const field = $("local-paths");
    const { paths } = await api("/api/outbound/choose", { kind });
    field.value = [...new Set([...field.value.split("\n"), ...paths].filter(Boolean))].join("\n");
    field.focus();
  },
  "phone-folders": async path => {
    const list = $("phone-folders"), field = $("dialog").querySelector('[name="phone"]');
    const result = await api("/api/storage/folder?" + new URLSearchParams({ path, generation: field.form.elements.generation.value }));
    if (!list.isConnected) return;
    field.value = result.path;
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
};

async function reviewOutbound(values) {
  const field = $("local-paths");
  const submitter = field.form.querySelector('button[type="submit"]');
  const title = submitter.textContent;
  submitter.textContent = "Checking files…";
  try {
    const review = await api("/api/outbound/review", { ...values, generation: Number(values.generation),
      paths: values.paths.split("\n").filter(Boolean), split: values.split === "on" });
    if (field.isConnected) outboundReview(review);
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
