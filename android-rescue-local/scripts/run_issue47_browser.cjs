/* Run the accepted and candidate Local applications against disposable stateful ADB fixtures. */
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const { execFileSync } = require("node:child_process");
const { chromium } = require("playwright");
const { fixture, wait, until, click, shell, command, waitLine, latency, navLatency, savePair } =
  require("./run_issue45_browser.cjs");

const [baselineRoot, outputArg] = process.argv.slice(2);
const output = path.resolve(outputArg);
const sha = root => execFileSync("git", ["-C", root, "rev-parse", "HEAD"], { encoding: "utf8" }).trim();
const result = { baseline: sha(baselineRoot), candidate: sha("."), checks: [], audit: [], measurements: {} };
const writeResult = () => fs.writeFileSync(path.join(output, "issue47-results.json"), JSON.stringify(result, null, 2) + "\n");
const note = (name, data = {}) => { console.log(name, JSON.stringify(data)); result.checks.push({ name, ...data }); writeResult(); };
const heading = (p, name) => p.getByRole("heading", { name, exact: true }).first().waitFor();
const text = (p, selector, hasText) => p.locator(selector).filter({ hasText }).first().waitFor();
const tab = (p, name) => p.getByRole("tab", { name, exact: true }).click();
const digest = bytes => crypto.createHash("sha256").update(bytes).digest("hex");
const longName = "Evening_" + "unbroken".repeat(16) + " café Ω.MP3";
const musicFiles = new Map([
  ["Music/Studio/Live/" + longName, "synthetic sample one"], ["Music/Studio/Live/notes.pdf", "outside category"],
  ["Music/Studio/Live/Song two.mp3", "sample two"], ["Music/Studio/video.mp4", "outside category"],
  ["Downloads/Live/Tape.OGG", "synthetic selected track\n".repeat(26000)], ["Documents/Live/Contracts.pdf", "outside category"],
  ["Music/Field/Dawn.flac", "another match"], ["Music/Field/Empty/notes.txt", "outside category"],
]);
const expectedMusic = [...musicFiles].filter(([name]) => /\.(mp3|ogg|flac)$/i.test(name));
const expectedPaths = ["Music/Studio/Live/" + longName, "Downloads/Live/Tape.OGG"];
const phonePath = name => "/storage/emulated/0/" + name;
const ctrl = (p, name) => p.getByRole("checkbox", { name, exact: true });
const show = (f, name) => path.join(f.phone, "sdcard", name);
function seed(f) {
  for (const [name, bytes] of musicFiles) {
    fs.mkdirSync(path.dirname(show(f, name)), { recursive: true });
    fs.writeFileSync(show(f, name), bytes);
  }
  fs.symlinkSync(show(f, "Music/Studio/Live/" + longName), show(f, "Music/alias.mp3"));
}
async function observePair(left, right, name, width, changed = true) {
  for (const p of [left, right]) {
    assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth), name + " page width");
    const dlg = p.getByRole("dialog");
    if (await dlg.isVisible()) {
      const bounds = await dlg.boundingBox();
      assert(bounds.x >= 0 && bounds.y >= 0 && bounds.x + bounds.width <= width, name + " dialog geometry");
    }
  }
  await savePair(left, right, width + "-" + name);
  result.audit.push({ width, view: name, changed });
}

async function stepCategories(page, isCandidate, label = /Audio/) {
  await click(page, "Rescue");
  await click(page, "Quick Rescue");
  await page.getByRole("checkbox", { name: label }).check();
  return click(page, isCandidate ? "Discover files" : "Review selection");
}
async function approveCase(page) {
  const legacyPermission = page.getByRole("checkbox", { name: /permission to copy these files/ });
  if (await legacyPermission.isVisible()) await legacyPermission.check();
  await click(page, "Start copy");
}
async function readyJob(f, id) {
  return until(async () => (await f.request("/api/transfers?id=" + id)).json,
    job => job && ["complete", "failed", "partial", "interrupted", "cancelled"].includes(job.state), "durable outcome");
}
async function recentJob(f, type, exclude = null) {
  return until(async () => (await f.request("/api/transfers?compact=1")).json.transfers.find(job =>
    job.scope.mode === type), job => job && job.id !== exclude, type + " job");
}
async function macLine(p, input, line) {
  const field = p.getByRole("textbox", { name: input, exact: true });
  await field.fill(line);
  await field.press("Enter");
}
const macPrompt = (p, line) => macLine(p, "Mac ADB prompt", line);
const macAnswer = (p, line) => macLine(p, "Mac ADB confirmation", line);
const transcript = (p, content) => text(p, "#terminal-transcript", content);
async function openMac(p, candidate) {
  await click(p, "New tab");
  await click(p, "Mac ADB");
  if (candidate) {
    await macAnswer(p, "yes");
    await transcript(p, "Example: pull");
  } else {
    await p.getByRole("checkbox", { name: /explicit authorization/ }).check();
    await click(p, "Open Mac ADB");
  }
}

function record(left, right, width) {
  if (process.env.RECORD_WORKSPACE === "0") return async () => {};
  const frames = path.join(output, "frames", String(width));
  fs.mkdirSync(frames, { recursive: true });
  let done = false;
  const times = [];
  const capture = (async () => {
    while (!done) {
      const now = performance.now(), index = times.length;
      await Promise.all([left, right].map((page, side) => page.screenshot({
        path: path.join(frames, side + "-" + index + ".jpg"), type: "jpeg", quality: 71, timeout: 12000,
      })));
      times.push(now);
      await wait(Math.max(0, 160 - (performance.now() - now)));
    }
  })();
  capture.catch(() => {});
  return async () => {
    done = true;
    await capture;
    const concat = side => {
      const file = path.join(frames, side + ".txt");
      const entries = times.map((time, i) => "file '" + side + "-" + i + ".jpg'\nduration " +
        Math.max(.04, ((times[i + 1] || time + 500) - time) / 1000).toFixed(3));
      fs.writeFileSync(file, entries.join("\n") + "\nfile '" + side + "-" + (times.length - 1) + ".jpg'\n");
      return file;
    };
    const movie = path.join(output, width + "-walkthrough.mp4");
    execFileSync("ffmpeg", ["-hide_banner", "-loglevel", "error", "-y", "-f", "concat", "-safe", "0", "-i", concat(0),
      "-f", "concat", "-safe", "0", "-i", concat(1), "-filter_complex", "hstack=inputs=2,format=yuv420p", "-threads", "2",
      "-c:v", "libx264", "-preset", "fast", "-crf", "25", "-movflags", "+faststart", movie]);
    result.audit.push({ width, videoFrames: times.length, recordedMs: times.at(-1) - times[0] });
    fs.rmSync(frames, { recursive: true, force: true });
  };
}

async function recordWalkthrough(browser, base, current, width) {
  const context = await browser.newContext({ viewport: { width, height: 800 } });
  const left = await context.newPage(), right = await context.newPage();
  const errors = [];
  const pair = (name, changed) => observePair(left, right, name, width, changed);
  const both = async name => Promise.all([click(left, name), click(right, name)]);
  for (const [page, device] of [[left, base], [right, current]]) {
    page.on("pageerror", error => errors.push(error.message));
    await page.goto(device.info.url + "/?token=" + device.info.token);
    await heading(page, "Your phone is ready");
  }
  const stopRecording = record(left, right, width);
  try {
    await pair("ready", false);
    await both("Transfers");
    await pair("transfers-empty", false);
    await both("Rescue");
    await both("Quick Rescue");
    await pair("categories");
    const baselineCalls = base.adbLog().length, candidateCalls = current.adbLog().length;
    await Promise.all([left, right].map(page => page.getByRole("checkbox", { name: /Audio/ }).check()));
    const candidateStart = performance.now();
    const baselineReady = click(left, "Review selection").then(() => heading(left, "From your phone"))
      .then(() => ({ ms: performance.now() - candidateStart, log: base.adbLog().slice(baselineCalls) }));
    await click(right, "Discover files");
    const catalogMs = await right.waitForFunction(() => catalogDraft?.page?.state === "ready", null, { timeout: 30000 })
      .then(() => performance.now() - candidateStart);
    const candidateLog = current.adbLog().slice(candidateCalls);
    const baseline = await baselineReady;
    assert(!candidateLog.some(line => /sha256sum/.test(line)));
    const preview = await right.evaluate(() => catalogDraft.page);
    assert.equal(preview.count, expectedMusic.length + 1);
    assert.equal(preview.known_bytes, expectedMusic.reduce((sum, [, bytes]) => sum + Buffer.byteLength(bytes), 26));
    assert.equal(preview.unknown_sizes, 0);
    if (width === 1280) assert(preview.examined > 100000);
    assert.equal(preview.selected, 0);
    await pair("discovered-folders");
    const navCalls = current.adbLog().length;
    await click(right, "Primary storage");
    await click(right, "Music");
    await click(right, "Studio");
    await click(right, "Live");
    await ctrl(right, "Select " + longName).waitFor();
    assert.equal(await right.locator(".catalog-row").count(), 2);
    await ctrl(right, "Select " + longName).check();
    await text(right, ".catalog-summary", "1 file selected");
    await click(right, "Up one folder");
    const folder = ctrl(right, "Select matching files in " + phonePath("Music/Studio/Live"));
    await folder.waitFor();
    assert.equal(await folder.evaluate(el => el.indeterminate), true);
    await click(right, "Up one folder");
    await click(right, "Up one folder");
    await click(right, "Downloads");
    await ctrl(right, "Select matching files in " + phonePath("Downloads/Live")).check();
    await text(right, ".catalog-summary", "2 files selected");
    await click(right, "View selected");
    await until(() => right.locator(".catalog-row").count(), count => count === 2, "selected file list");
    await right.getByRole("searchbox", { name: "Filter this list" }).fill("tape");
    await until(() => right.locator(".catalog-row").count(), count => count === 1, "filtered selected page");
    await text(right, ".catalog-summary", "2 files selected");
    assert(!current.adbLog().slice(navCalls).some(line => /scope-v[12]|[" ]find /.test(line)));
    await both("Terminal");
    await both("Power");
    await Promise.all([shell(left, true), shell(right, true)]);
    await pair("power-phone-shell", false);
    await both("Basic");
    await text(right, ".catalog-summary", "2 files selected");
    await pair("selection-with-drawer");
    const newFile = show(current, "Downloads/Live/New after discovery.mp3");
    fs.writeFileSync(newFile, "outside the discovered selection");
    const reviewCalls = current.adbLog().length, reviewStart = performance.now();
    await click(right, "Review selection");
    await heading(right, "From your phone");
    const selectedReviewMs = performance.now() - reviewStart;
    const reviewed = await right.evaluate(() => review);
    assert.deepEqual(reviewed.files.map(item => item.path).sort(), expectedPaths.map(phonePath).sort());
    const phoneHashes = current.adbLog().slice(reviewCalls).filter(line => /sha256sum /.test(line));
    assert.equal(phoneHashes.length, 2);
    assert(phoneHashes.every(line => expectedPaths.some(expected => JSON.parse(line).at(-1).includes(expected))));
    await pair("selected-review");
    note("Same mixed fixtures, baseline all-match review and candidate discovery plus selected-only review", {
      width, baselineMs: baseline.ms, catalogMs, selectedReviewMs, baselineTransportCalls: transportCalls(baseline.log),
      catalogTransportCalls: transportCalls(candidateLog), discoveryHashes: 0, selectedHashes: phoneHashes.length,
      examined: preview.examined, matches: preview.count,
    });
    await click(right, "Change destination");
    await right.getByLabel("Mac output folder").fill(path.join(current.info.mac, "Reviewed destination"));
    await click(right, "Review new destination");
    await heading(right, "From your phone");
    assert.equal((await current.request("/api/transfers/start", {
      generation: reviewed.generation, review: reviewed.review, acknowledged: true,
    })).code, 409);
    const legacyPermission = right.getByRole("checkbox", { name: /permission to copy these files/ });
    assert.equal(await right.getByRole("button", { name: "Start copy", exact: true }).isDisabled(),
      await legacyPermission.isVisible());
    for (const f of [base, current]) f.set({ hold_file: "Tape.OGG" });
    await Promise.all([approveCase(left), approveCase(right)]);
    const [lJob, rJob] = await Promise.all([recentJob(base, "case"), recentJob(current, "case")]);
    await Promise.all([base, current].map(f => until(() => {
      const checkpoint = path.join(f.phone, "copy-checkpoint.json");
      return fs.existsSync(checkpoint) && JSON.parse(fs.readFileSync(checkpoint));
    }, progress => progress?.file === "Tape.OGG" && progress.bytes < progress.size, "active partial pull")));
    await Promise.all([heading(left, "Copying…"), heading(right, "Copying…")]);
    await pair("copy-progress");
    for (const f of [base, current]) f.set({ hold_file: null });
    const [old, saved] = await Promise.all([readyJob(base, lJob.id), readyJob(current, rJob.id)]);
    assert(["complete", "partial"].includes(old.state));
    assert.equal(old.unique_saved, preview.count);
    assert.equal(saved.state, "complete");
    assert.equal(saved.unique_saved, 2);
    fs.rmSync(newFile);
    assert.deepEqual(saved.files.map(file => file.path).sort(), expectedPaths.map(phonePath).sort());
    for (const file of saved.files) {
      const bytes = fs.readFileSync(path.join(saved.scope.destination, file.result.local_rel));
      const match = phonePath(expectedPaths[0]) === file.path ? expectedPaths[0] : expectedPaths[1];
      assert.equal(bytes.toString(), musicFiles.get(match));
      assert.equal(file.result.receipt.sha256, digest(bytes));
      assert.equal(file.result.comparison, "source-verified");
    }
    await Promise.all([heading(left, old.state === "partial" ? "Copy finished with issues" : "Copy complete"), heading(right, "Copy complete")]);
    await pair("copy-result");
    await both("View report");
    await Promise.all([heading(left, "Transfer report"), heading(right, "Transfer report")]);
    await pair("transfer-report");
    await right.locator(".report-history summary").first().click();
    await click(right, "View attempt files");
    await heading(right, "Files recorded in attempt 1");
    await click(right, "All files · 2");
    await right.getByRole("heading", { name: "Files recorded in attempt 1" }).waitFor({ state: "detached" });
    await right.locator(".report-file > summary").first().click();
    await text(right, ".report-evidence", "Saved SHA-256");
    await pair("report-evidence");
    await both("Close dialog");
    await both("Terminal options");
    await pair("phone-menu");
    await right.keyboard.press("ArrowDown");
    assert.equal(await right.evaluate(() => document.activeElement.getAttribute("role")), "menuitem");
    await right.keyboard.press("Escape");
    assert.equal(await right.evaluate(() => document.activeElement.getAttribute("aria-expanded")), "false");
    await click(left, "Close dialog");
    await both("Power");
    await Promise.all([openMac(left, false), openMac(right, true)]);
    await pair("mac-guidance");
    const lPull = 'pull "/sdcard/' + expectedPaths[0] + '" "' + base.info.mac + '/"';
    const rPull = 'pull "/sdcard/' + expectedPaths[0] + '" "' + current.info.mac + '/"';
    await Promise.all([macPrompt(left, lPull), macPrompt(right, rPull)]);
    await right.getByRole("textbox", { name: "Mac ADB confirmation" }).waitFor();
    await heading(left, "Review your selection");
    assert.equal(await right.getByRole("dialog").isVisible(), false);
    await pair("mac-approval");
    await macAnswer(right, "help");
    await transcript(right, "Type y or yes to copy");
    await macAnswer(right, "");
    await transcript(right, "Copy cancelled.");
    assert.equal(fs.existsSync(path.join(current.info.mac, longName)), false);
    await macPrompt(right, rPull);
    await transcript(right, "Save to");
    await Promise.all([approveCase(left), macAnswer(right, "yes")]);
    await transcript(right, "Receipt recorded in Transfers.");
    await pair("mac-saved");
    const macJob = await readyJob(current, (await recentJob(current, "mac")).id);
    const macBytes = fs.readFileSync(path.join(current.info.mac, longName));
    assert.equal(macBytes.toString(), musicFiles.get(expectedPaths[0]));
    assert.equal(macJob.files[0].result.receipt.sha256, digest(macBytes));
    await macPrompt(right, rPull);
    await macAnswer(right, "y");
    await transcript(right, "destination filename already exists");
    await Promise.all([macPrompt(left, 'pull "/sdcard/Music/Missing.mp3" "' + base.info.mac + '/"'),
      macPrompt(right, 'pull "/sdcard/Music/Missing.mp3" "' + current.info.mac + '/"')]);
    await transcript(right, "Path not found");
    await heading(left, "Review your selection");
    await pair("mac-missing");
    await click(left, "Back to Mac ADB");
    await both("Terminal options");
    await pair("mac-menu");
    await right.keyboard.press("Escape");
    await click(left, "Close dialog");
    await both("Basic");
    await pair("basic-roundtrip");
    assert.deepEqual(errors, []);
    note("Verified actual case and Mac bytes, receipts, scoped selection, inline default cancellation, collision and missing path", { width });
    if (width === 1280 && process.env.RECORD_WORKSPACE !== "0") await wait(500);
  } finally {
    if (errors.length) note("Page errors", { width, errors });
    try { await stopRecording(); }
    finally { await context.close(); }
  }
}

const transportCalls = log => log.map(line => JSON.parse(line)).filter(args =>
  args[0] === "-t" && ["shell", "exec-out"].includes(args[2])).length;
async function openPage(browser, f, width, height) {
  const page = await browser.newPage({ viewport: { width, height } });
  await page.goto(f.info.url + "/?token=" + f.info.token);
  return page;
}
async function measure(browser, base, current) {
  for (const [name, f] of [["baseline", base], ["candidate", current]]) {
    const p = await openPage(browser, f, 1280, 800);
    await click(p, "Power");
    await shell(p, true);
    result.measurements[name] = { ...await latency(p, true, "issue47-" + name, 12),
      navigation_ms: await navLatency(p, 12) };
    await p.close();
  }
  note("Focused renderer-visible PTY and mode timing, 12 samples per workload and revision", result.measurements);
}

async function auditCompact(browser, base, current) {
  const pages = await Promise.all([base, current].map(f => openPage(browser, f, 660, 600)));
  const [left, right] = pages;
  const both = async label => Promise.all(pages.map(page => click(page, label)));
  const pair = (name, changed = false) => observePair(left, right, name, 660, changed);
  try {
    await both("Files");
    await right.locator(".filename, .file-button").first().waitFor();
    assert(!(await right.locator("#message").textContent()).includes("Cannot read properties"));
    await pair("files");
    await both("Go to path");
    await pair("go-to-path");
    await both("Close dialog");
    await both("Search subfolders");
    await pair("search");
    await Promise.all(pages.map(page => page.getByLabel("File name contains").fill("no-matching-synthetic-name")));
    await both("Search");
    await Promise.all(pages.map(page => text(page, ".search-status", "0 results")));
    await pair("search-empty");
    await both("Close results");
    for (const label of ["Settings", "Diagnostics", "Operations", "Rescue History", "Connection help"]) {
      await both("Tools");
      if (label === "Settings") await pair("tools");
      await both(label);
      await Promise.all(pages.map(page => page.getByRole("dialog").waitFor()));
      await pair(label.toLowerCase().replaceAll(" ", "-"));
      if (label === "Connection help") {
        await both("Wi-Fi setup");
        await pair("wifi-pair");
        await both("Already paired");
        await pair("wifi-connect");
      }
      await both("Close dialog");
    }
    await both("Tools");
    await both("Advanced acquisition");
    await pair("advanced");
    for (const id of ["apks", "appdata", "providers", "metadata", "bugreport", "hash", "auto", "scrcpy"]) {
      await Promise.all(pages.map(page => page.locator('[data-key="tool-' + id + '"]').click()));
      await pair("advanced-" + id);
      await both("Close dialog");
      if (id !== "scrcpy") {
        await both("Tools");
        await both("Advanced acquisition");
      }
    }
    await both("Rescue");
    await both("Terminal");
    await both("Power");
    await Promise.all(pages.map(page => shell(page, true)));
    await Promise.all(pages.map(page => command(page, true, "echo audit-find-output")));
    await Promise.all(pages.map(page => waitLine(page, true, "audit-find-output")));
    await both("Terminal options");
    await pair("phone-menu-stress", true);
    await both("Search output");
    await right.getByLabel("Find in output").fill("audit-find-output");
    await left.getByLabel("Find in transcript").fill("audit-find-output");
    await both("Find");
    await text(right, "#terminal-inline pre", "audit-find-output");
    await pair("terminal-search", true);
    await click(left, "Close dialog");
    await click(right, "Close search");
    await both("Basic");
    await Promise.all(pages.map(page => page.getByRole("separator", { name: "Terminal dock height" }).press("ArrowUp")));
    await both("Transfers");
    await Promise.all(pages.map(page => page.getByRole("button", { name: "View report", exact: true }).first().click()));
    await Promise.all(pages.map(page => heading(page, "Transfer report")));
    await pair("report-stress", true);
    await right.locator(".report-file > summary").first().click();
    await pair("report-path-stress", true);
    await both("Close dialog");
    await stepCategories(right, true);
    await click(right, "Primary storage");
    await click(right, "Music");
    await click(right, "Studio");
    await click(right, "Live");
    await pair("catalog-long-name-stress", true);
    assert(await right.getByRole("button", { name: "Review selection", exact: true }).isVisible());
    const [priorBase, prior] = await Promise.all([base.state(), current.state()]);
    base.set({ visible: false }); current.set({ visible: false });
    await both("Rescue");
    await Promise.all(pages.map(page => heading(page, "Your phone disconnected")));
    await pair("disconnected");
    assert.equal((await current.request("/api/catalog?" + new URLSearchParams({
      id: "retired", generation: prior.connection_generation,
    }))).code, 409);
    base.set({ visible: true, transport_id: 2 }); current.set({ visible: true, transport_id: 2 });
    await Promise.all(pages.map(page => heading(page, "Your phone is ready")));
    assert.notEqual((await base.state()).connection_generation, priorBase.connection_generation);
    assert.notEqual((await current.state()).connection_generation, prior.connection_generation);
    await pair("reconnected");
    for (const f of [base, current]) f.set({ authorized: false });
    await Promise.all(pages.map(page => heading(page, "Approve connection on your phone")));
    await pair("usb-authorization");
    for (const f of [base, current]) f.set({ authorized: true, second_device: true });
    await both("Choose another phone");
    await Promise.all(pages.map(page => heading(page, "Choose your Android phone")));
    await pair("multiple-phones");
    await both("Close dialog");
    for (const f of [base, current]) {
      await f.request("/api/disconnect", {});
      f.set({ second_device: false, endpoint: "192.0.2.15:39111", pairing_address: "192.0.2.15:37123", transport_id: 3 });
    }
    await both("Connect over Wi-Fi");
    await Promise.all(pages.map(async page => {
      await page.getByLabel("Pairing address and port").fill("192.0.2.15:37123");
      await page.getByLabel("Pairing code").fill("123456");
    }));
    await both("Pair this Mac");
    await Promise.all(pages.map(page => page.getByLabel("Connection address and port").fill("192.0.2.15:39111")));
    await both("Connect");
    await Promise.all(pages.map(page => text(page, "#connection-status", "Wi-Fi connected")));
    await pair("wifi-verified");
    note("Compact actual views, dialogs, keyboard controls, drawer resize and reconnect", { width: 660, height: 600 });
  } finally {
    await Promise.all(pages.map(page => page.close()));
  }
}

async function validateCatalog(f) {
  const generation = (await f.state()).connection_generation;
  const load = async (task, query = {}) => (await f.request("/api/catalog?" + new URLSearchParams({
    id: task.id, generation, ...query,
  }))).json;
  const start = async categories => {
    const task = await f.request("/api/catalog/start", { generation, categories });
    assert.equal(task.code, 202);
    const page = await until(() => load(task.json), value => value.state === "ready", "catalog completed", 35000);
    return [task.json, page];
  };
  const select = (task, revision, scope) => f.request("/api/catalog/select", { id: task.id, generation, revision, ...scope });
  const commands = f.adbLog().length;
  const [task, page] = await start(["documents", "downloads", "app-media", "audio", "photos", "videos", "backups"]);
  const folder = phonePath("ZZ qualification/z_late");
  const first = await load(task, { folder, offset: 0 });
  const last = await load(task, { folder, offset: 50 });
  assert.equal(first.total, 66);
  assert.equal(first.rows.length, 50);
  assert.equal(last.rows.length, 16);
  assert.equal(new Set([...first.rows, ...last.rows].map(row => row.path)).size, 66);
  assert(first.rows.concat(last.rows).some(row => row.name === "draft café.docx"));
  assert(page.examined > 100000);
  assert(!f.adbLog().slice(commands).some(line => /sha256sum/.test(line)));
  assert.equal((await select(task, 0, { file: 500000, checked: true })).code, 400);
  const [chosen] = first.rows.filter(row => row.name === "draft café.docx");
  assert.equal((await select(task, 0, { file: chosen.id, checked: true })).code, 200);
  assert.equal((await select(task, 0, { folder: "/", checked: true })).code, 400);
  assert.equal((await f.request("/api/preflight/start", {
    generation, catalog: { id: task.id, revision: 1 }, paths: ["/system/build.prop"],
  })).code, 400);
  fs.appendFileSync(show(f, "ZZ qualification/z_late/draft café.docx"), "mutation after discovery");
  const admitted = await f.request("/api/preflight/start", { generation, catalog: { id: task.id, revision: 1 } });
  assert.equal(admitted.code, 202);
  const reviewed = await until(async () => (await f.request("/api/preflight?" + new URLSearchParams({ ...admitted.json }))).json,
    value => value.state === "ready", "changed selection review");
  assert.equal(reviewed.file_count, 0);
  assert(reviewed.exclusions.some(row => row.reason === "source-changed"));
  assert.equal((await select(task, 1, { folder, checked: true })).code, 200);
  assert.equal((await f.request("/api/transfers/start", { generation, review: reviewed.review, acknowledged: true })).code, 409);
  f.set({ extra_storage: ["CAFE-00FF"], denied: [phonePath("Music/Field/Dawn.flac")],
    unknown_sizes: [phonePath("Music/recording.ogg")] });
  const [partial, partialPage] = await start(["audio"]);
  assert(partialPage.partial);
  assert.equal(partialPage.count, expectedMusic.length);
  assert.equal(partialPage.unknown_sizes, 1);
  assert((await load(partial, { section: "coverage" })).rows.some(row => row.reason === "root-unavailable"));
  assert((await load(partial, { section: "exclusions" })).rows.some(row => row.reason === "permission-denied"));
  assert.equal((await f.request("/api/preflight/start", {
    generation, catalog: { id: task.id, revision: 2 },
  })).code, 409);
  assert.equal((await select(partial, 0, { folder: "/", checked: true })).code, 200);
  const partialReview = (await f.request("/api/preflight/start", {
    generation, catalog: { id: partial.id, revision: 1 },
  })).json;
  await until(async () => (await f.request("/api/preflight?" + new URLSearchParams(partialReview))).json,
    data => data.state === "ready", "review with incomplete catalog coverage");
  assert.equal((await f.request("/api/transfers/start", { generation, review: partialReview.id, acknowledged: true })).code, 400);
  f.set({ extra_storage: [], denied: [], unknown_sizes: [], find_delay: 10 });
  const pidFile = path.join(f.phone, "find-pid");
  fs.rmSync(pidFile, { force: true });
  const running = (await f.request("/api/catalog/start", { generation, categories: ["documents"] })).json;
  const pid = await until(() => fs.existsSync(pidFile) && Number(fs.readFileSync(pidFile)), Boolean, "live find child");
  await f.request("/api/catalog/cancel", { id: running.id, generation });
  await until(() => load(running), data => data.state === "cancelled", "catalog cancelled");
  assert.throws(() => process.kill(pid, 0), { code: "ESRCH" });
  f.set({ find_delay: 0 });
  note("Catalog pagination, all categories, alias deduplication, stale revision, changed size, denied and missing coverage, and actual scan cancellation");
}
async function validateMac(f) {
  const generation = (await f.state()).connection_generation;
  const tabs = await Promise.all([0, 1].map(async () =>
    (await f.request("/api/mac-adb/new", { generation, authorized: true })).json.id));
  const requests = tabs.map(() => crypto.randomUUID());
  const pull = 'pull "/sdcard/Music/Studio/Live/Song two.mp3" "' + f.info.mac + '/"';
  const reviews = await Promise.all(tabs.map(async (tab, i) => {
    const result = await f.request("/api/mac-adb/command", { generation, tab, request: requests[i], command: pull });
    assert.equal(result.code, 200);
    return result.json.review;
  }));
  const confirm = (index, response, review = reviews[index]) =>
    f.request("/api/mac-adb/confirm", { generation, tab: tabs[index], review, response });
  assert.equal((await confirm(1, "yes", reviews[0])).code, 409);
  assert.equal((await confirm(0, "nonsense")).json.pending, true);
  assert.equal((await f.request("/api/transfers/start", {
    generation, review: reviews[0], tab: tabs[0], acknowledged: true,
  })).code, 409);
  await f.request("/api/mac-adb/interrupt", { generation, tab: tabs[0], request: requests[0] });
  assert.equal((await confirm(0, "yes")).code, 409);
  const accepted = await confirm(1, "y");
  assert.equal(accepted.code, 200);
  assert.equal((await confirm(1, "y")).code, 409);
  const complete = await readyJob(f, accepted.json.id);
  assert.equal(complete.state, "complete");
  const bytes = fs.readFileSync(path.join(f.info.mac, "Song two.mp3"));
  assert.equal(complete.files[0].result.receipt.sha256, digest(bytes));
  const request = crypto.randomUUID();
  f.set({ metadata_delay: 8 });
  const offset = f.adbLog().length;
  const checking = f.request("/api/mac-adb/command", { generation, tab: tabs[0], request, command: pull });
  await until(() => f.adbLog().slice(offset).some(line => line.includes("scope-v2")), Boolean, "active Mac metadata probe");
  const interrupted = await f.request("/api/mac-adb/interrupt", { generation, tab: tabs[0], request });
  assert.equal(interrupted.json.ok, true);
  assert.equal((await checking).code, 409);
  f.set({ metadata_delay: 0 });
  const newReview = (await f.request("/api/mac-adb/command", { generation, tab: tabs[0], request: crypto.randomUUID(), command: pull })).json;
  assert(newReview.review);
  assert.equal((await f.request("/api/mac-adb/close", { generation, tab: tabs[0] })).code, 200);
  assert.equal((await confirm(0, "y", newReview.review)).code, 409);
  note("Mac confirmation token is consumed once, isolated by tab and rejected by legacy admission");
}

async function validateMetadataCopy(browser, f) {
  const page = await openPage(browser, f, 1280, 800);
  const folder = "Metadata compatibility", name = "unchanged.mp4";
  const source = show(f, folder + "/" + name);
  const bytes = Buffer.alloc(23131228, "synthetic metadata fixture\n");
  fs.mkdirSync(path.dirname(source), { recursive: true });
  fs.writeFileSync(source, bytes);
  execFileSync("python3", ["-c", "import os,sys; os.utime(sys.argv[1], ns=(0,1797095959775999947))", source]);
  const stamp = "2026-12-12 22:49:19.775999947 +0530";
  const [priorCase, priorMac] = await Promise.all([recentJob(f, "case"), recentJob(f, "mac")]);
  f.set({ metadata_shell: true });
  function verify(job) {
    assert.equal(job.state, "complete");
    assert.equal(job.unique_saved, 1);
    const [file] = job.files;
    assert.equal(file.modified, stamp);
    assert.equal(file.review_sha256, null);
    assert.equal(file.result.comparison, "locally-verified");
    assert.equal(file.result.receipt.size, bytes.length);
    assert.equal(file.result.receipt.sha256, digest(bytes));
    assert.deepEqual(fs.readFileSync(path.join(job.scope.destination, file.result.local_rel)), bytes);
  }
  try {
    await stepCategories(page, true, /Videos/);
    await click(page, "Primary storage");
    await click(page, folder);
    await ctrl(page, "Select " + name).check();
    await click(page, "Review selection");
    await heading(page, "From your phone");
    await approveCase(page);
    verify(await readyJob(f, (await recentJob(f, "case", priorCase.id)).id));
    await heading(page, "Copy complete");
    await click(page, "Terminal");
    await click(page, "Power");
    await openMac(page, true);
    await macPrompt(page, 'pull "/sdcard/' + folder + '/' + name + '" "' + f.info.mac + '/"');
    await macAnswer(page, "yes");
    await transcript(page, "Receipt recorded in Transfers.");
    verify(await readyJob(f, (await recentJob(f, "mac", priorMac.id)).id));
    note("Basic and inline Mac ADB saved the unchanged Android metadata fixture", {
      size: bytes.length, modified: stamp, sha256: digest(bytes),
    });
  } finally {
    f.set({ metadata_shell: false });
    await page.close();
  }
}

async function auditRecovery(browser, base, current) {
  const devices = [base, current];
  const pages = await Promise.all(devices.map(f => openPage(browser, f, 660, 600)));
  const pair = name => observePair(pages[0], pages[1], name, 660, true);
  const payload = [["a.txt", "First file"], ["b.txt", "Second file"], ["c.bin", "continued recovery\n".repeat(32000)]];
  try {
    const jobs = await Promise.all(devices.map(async (f, i) => {
      fs.mkdirSync(show(f, "Recovery"), { recursive: true });
      for (const [name, bytes] of payload) fs.writeFileSync(show(f, "Recovery/" + name), bytes);
      f.set({ hold_file: "c.bin" });
      const generation = (await f.state()).connection_generation;
      const preflight = await f.request("/api/transfers/review", { generation,
        paths: payload.map(([name]) => phonePath("Recovery/" + name)) });
      assert.equal(preflight.code, 200);
      const accepted = await f.request("/api/transfers/start", { generation, review: preflight.json.review, acknowledged: true });
      assert.equal(accepted.code, 200);
      await click(pages[i], "Transfers");
      await pages[i].locator('#content [data-value="' + accepted.json.id + '"][data-act="show-job"]').click();
      const marker = path.join(f.phone, "copy-checkpoint.json");
      await until(() => fs.existsSync(marker) && JSON.parse(fs.readFileSync(marker)),
        bytes => bytes?.file === "c.bin" && bytes.bytes < bytes.size, "interruption checkpoint");
      return accepted.json.id;
    }));
    devices.forEach(f => f.set({ visible: false }));
    await Promise.all(pages.map(page => heading(page, "Interrupted — phone disconnected")));
    await pair("transfer-interrupted");
    devices.forEach(f => f.set({ visible: true, transport_id: 2, hold_file: null, props: { "ro.serialno": "SYNTHETIC-WRONG-PHONE" } }));
    await Promise.all(pages.map(page => text(page, ".notice", "Different phone refused")));
    await pair("transfer-wrong-phone");
    devices.forEach(f => f.set({ visible: true, transport_id: 3, props: {} }));
    await Promise.all(pages.map(page => text(page, ".notice", "Same phone verified")));
    await pair("transfer-resume");
    await Promise.all(pages.map(page => click(page, "Resume copy")));
    const results = await Promise.all(devices.map((f, i) => until(async () => (await f.request("/api/transfers?id=" + jobs[i])).json,
      job => job.state === "complete" && job.attempts.length === 2, "resumed durable evidence")));
    for (const job of results) {
      assert.deepEqual([job.unique_saved, job.attempts[1].counts.copied, job.attempts[1].counts.reused], [3, 1, 2]);
      for (const file of job.files) {
        const saved = fs.readFileSync(path.join(job.scope.destination, file.result.local_rel));
        assert.equal(saved.toString(), payload.find(([name]) => name === path.basename(file.path))[1]);
        assert.equal(file.result.receipt.sha256, digest(saved));
      }
    }
    await Promise.all(pages.map(page => heading(page, "Copy complete")));
    await pair("transfer-recovered");
    note("Browser mid-copy interruption, wrong-phone refusal, explicit resume and verified recovery receipts", { width: 660 });
  } finally {
    await Promise.all(pages.map(page => page.close()));
  }
}

(async () => {
  let browser, base, current;
  try {
    browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined, args: ["--no-sandbox"] });
    result.environment = { browser: browser.version(), node: process.version, platform: process.platform,
      simulation: "stateful ADB with real host-filesystem fixture bytes and a host Bash PTY" };
    for (const width of process.env.ISSUE47_WIDTHS?.split(",").map(Number) || [1280, 800]) {
      [base, current] = await Promise.all([baselineRoot, "."].map(root => fixture(root, { largeCatalog: width === 1280 })));
      [base, current].forEach(seed);
      if (width === 1280 && process.env.SKIP_MEASURE !== "1") await measure(browser, base, current);
      await recordWalkthrough(browser, base, current, width);
      if (width === 1280) {
        await validateCatalog(current);
        await validateMac(current);
        await validateMetadataCopy(browser, current);
        await auditRecovery(browser, base, current);
        await auditCompact(browser, base, current);
      }
      await Promise.all([base.close(), current.close()]);
      base = current = null;
    }
    note("Browser qualification complete");
  } catch (error) {
    note("FAILED", { error: error.message, stack: error.stack });
    process.exitCode = 1;
  } finally {
    await browser?.close();
    await Promise.all([base?.close(), current?.close()]);
  }
})();
