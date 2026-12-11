/* Runs both real checkouts against identical, disposable synthetic data.
 * Dependencies for evidence capture only: Playwright, Chromium and FFmpeg. */
const assert = require("node:assert/strict");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawn, execFileSync } = require("node:child_process");
const { chromium } = require("playwright");

const [baselineRoot, outputPath] = process.argv.slice(2);
if (!baselineRoot || !outputPath) throw Error("Usage: node scripts/run_issue45_browser.cjs BASELINE_LOCAL_DIR OUTPUT_DIR");
const output = path.resolve(outputPath);
fs.mkdirSync(output, { recursive: true });
const frames = path.join(output, "frames");
fs.mkdirSync(frames, { recursive: true });
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const gitSHA = root => execFileSync("git", ["-C", root, "rev-parse", "HEAD"], { encoding: "utf8" }).trim();
const result = { baseline: gitSHA(baselineRoot), candidate: gitSHA("."), measurements: {}, checks: [] };
const note = (name, properties = {}) => {
  result.checks.push({ name, ...properties });
  fs.writeFileSync(path.join(output, "results.json"), JSON.stringify(result, null, 2) + "\n");
  console.log(name, JSON.stringify(properties));
};
const msStats = samples => {
  const sorted = [...samples].sort((a, b) => a - b);
  return { n: sorted.length, p50: sorted[Math.ceil(sorted.length * .5) - 1],
    p95: sorted[Math.ceil(sorted.length * .95) - 1], p99: sorted[Math.ceil(sorted.length * .99) - 1] };
};
async function until(read, check, name, timeout = 20000) {
  const deadline = performance.now() + timeout;
  while (performance.now() < deadline) {
    const value = await read();
    if (check(value)) return value;
    await wait(60);
  }
  throw Error("Timed out: " + name);
}
async function fixture(root, { largeCatalog = true } = {}) {
  const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "issue45-browser-"));
  const control = path.join(scratch, "control.json");
  const log = fs.openSync(path.join(scratch, "server.log"), "w");
  const child = spawn("python3", ["-B", "scripts/workspace_browser_fixture.py", control,
    "--app-root", path.resolve(root), "--native-shell", ...(largeCatalog ? ["--large-catalog"] : [])],
    { env: { ...process.env, ANDROID_RESCUE_SIM_COPY_DELAY: ".04" }, stdio: ["ignore", log, log] });
  fs.closeSync(log);
  const info = await until(() => fs.existsSync(control) && JSON.parse(fs.readFileSync(control)), Boolean, "fixture start", 120000);
  const phone = path.dirname(info.state);
  const large = path.join(phone, "sdcard", "Downloads", "background copy.mp4");
  const handle = fs.openSync(large, "w");
  fs.ftruncateSync(handle, 80 * 1024 * 1024);
  fs.closeSync(handle);
  for (const relative of ["Music/recording.ogg", "Backups/backup.ZIP", "Android/media/demo/app-media.sample",
    "Download/untyped-download.sample"]) {
    const filepath = path.join(phone, "sdcard", relative);
    fs.mkdirSync(path.dirname(filepath), { recursive: true });
    fs.writeFileSync(filepath, "synthetic coverage fixture");
  }
  const request = async (url, data, headers = {}) => {
    const response = await fetch(info.url + url, {
      method: data === undefined ? "GET" : "POST",
      headers: { "X-Rescue-Token": info.token, "Content-Type": "application/json", ...headers },
      body: data === undefined ? undefined : JSON.stringify(data),
    });
    return { code: response.status, json: await response.json().catch(() => null) };
  };
  const state = async () => (await request("/api/state")).json;
  const adbLog = () => fs.existsSync(path.join(phone, "adb-calls.log")) ?
    fs.readFileSync(path.join(phone, "adb-calls.log"), "utf8").trim().split("\n") : [];
  const initial = await request("/api/connect", { serial: "SIMULATOR-001" });
  assert.equal(initial.code, 200);
  return {
    child, info, phone, request, state, adbLog,
    set(changes) {
      fs.writeFileSync(info.state + ".new", JSON.stringify({ ...JSON.parse(fs.readFileSync(info.state)), ...changes }));
      fs.renameSync(info.state + ".new", info.state);
    },
    async close() {
      const exited = new Promise(resolve => child.once("exit", resolve));
      child.kill("SIGINT");
      await Promise.race([exited, wait(4000)]);
      if (child.exitCode === null) child.kill();
      fs.rmSync(scratch, { recursive: true, force: true });
    },
  };
}
const button = (p, name) => p.getByRole("button", { name, exact: true });
const click = (p, name) => button(p, name).or(p.getByRole("menuitem", { name, exact: true })).click({ timeout: 10000 });
const pause = (p, timeout = 300) => p.waitForTimeout(timeout);
const grid = () => {
  const term = activeTab().term, b = term.buffer.active;
  return { cols: term.cols, rows: term.rows, x: b.cursorX, y: b.cursorY,
    lines: Array.from({ length: b.length }, (_, i) => b.getLine(i).translateToString(true)) };
};
const waitLine = (p, native, text) => p.waitForFunction(({ native, text }) => {
  if (!native) return document.querySelector("#terminal-transcript").textContent.split("\n").includes(text);
  const b = activeTab().term.buffer.active;
  return Array.from({ length: b.length }, (_, i) => b.getLine(i).translateToString(true)).includes(text);
}, { native, text }, { timeout: 20000 });
const shellInput = (p, native) => p.getByRole("textbox", { name: native ? "Phone Shell input" : "Phone Shell prompt", exact: true });
async function paste(input, text) {
  await input.focus();
  await input.evaluate((element, value) => {
    const clipboardData = new DataTransfer();
    clipboardData.setData("text/plain", value);
    element.dispatchEvent(new ClipboardEvent("paste", { clipboardData, bubbles: true, cancelable: true }));
  }, text);
}
async function command(p, native, text) {
  const input = shellInput(p, native);
  if (native) await paste(input, text);
  else await input.fill(text);
  await input.press("Enter");
}
async function shell(p, native) {
  const previous = await p.evaluate(() => activeTab()?.id);
  await click(p, "New tab"); await click(p, "Phone Shell");
  await p.waitForFunction(previous => activeTab() && activeTab().id !== previous && tabReady(activeTab()), previous ?? null);
  await shellInput(p, native).waitFor();
  if (native) await p.waitForFunction(() => activeTab().liveOutput && activeTab().offset > 0);
}
async function latency(p, native, marker, count) {
  const commandMs = [], keyMs = [];
  for (let i = 0; i < count; i++) {
    const text = marker + "-" + i + "-";
    const input = shellInput(p, native);
    if (native) { await input.focus(); await p.keyboard.type("echo " + text); }
    else await input.fill("echo " + text);
    await p.evaluate(() => {
      window.echoStart = null;
      document.addEventListener("keydown", () => { window.echoStart = performance.now(); }, { capture: true, once: true });
    });
    await input.press("Enter");
    try { await waitLine(p, native, text); }
    catch (error) { throw Error(text + " was not visible: " + (native ? JSON.stringify(await p.evaluate(grid)) : await p.locator("#terminal").innerText()), { cause: error }); }
    commandMs.push(await p.evaluate(() => new Promise(resolve => requestAnimationFrame(() => resolve(performance.now() - window.echoStart)))));
    if (!native) continue;
    await p.evaluate(() => {
      document.addEventListener("keydown", () => { window.echoStart = performance.now(); }, { capture: true, once: true });
    });
    await p.keyboard.press("z");
    await p.waitForFunction(() => {
      const b = activeTab().term.buffer.active;
      return b.getLine(b.baseY + b.cursorY)?.translateToString().includes("$ z");
    });
    keyMs.push(await p.evaluate(() => new Promise(resolve => requestAnimationFrame(() => resolve(performance.now() - window.echoStart)))));
    await p.keyboard.press("Backspace");
  }
  return { enter_to_visible_ms: msStats(commandMs), key_to_visible_ms: native ? msStats(keyMs) : null };
}
async function navLatency(p, count) {
  const times = [];
  for (let i = 0; i < count; i++) {
    times.push(await p.evaluate(() => new Promise(resolve => {
      const target = document.body.classList.contains("power-mode") ? "basic" : "power";
      const start = performance.now();
      document.querySelector('[data-key="mode-' + target + '"]').click();
      requestAnimationFrame(() => resolve(performance.now() - start));
    })));
  }
  return msStats(times);
}
async function docsReview(p) {
  await click(p, "Rescue"); await click(p, "Quick Rescue");
  await p.getByRole("checkbox", { name: /Documents/ }).check();
  if (await button(p, "Discover files").isVisible()) {
    // Issue #45 measured the compatibility all-category preflight workload.
    // The separate issue #47 runner measures the new selective journey.
    await p.evaluate(() => { beginReview({ categories: ["documents"] }, "choose"); });
  } else {
    await click(p, "Review selection");
  }
}
async function backgroundCopy(p) {
  await click(p, "Files"); await click(p, "Go to path");
  await p.getByLabel("Phone path", { exact: true }).fill("/sdcard/Downloads/background copy.mp4");
  await click(p, "Review path");
  await p.getByRole("checkbox", { name: /permission to copy these files/ }).check();
  await click(p, "Start copy");
}
let captureQueue = Promise.resolve();
function captureExclusive(action) {
  const next = captureQueue.then(action);
  captureQueue = next.catch(() => {});
  return next;
}
async function sameSize(a, b, width, height) {
  await captureExclusive(() => Promise.all([a, b].map(async page => {
    await page.setViewportSize({ width, height });
    await page.waitForFunction(({ width, height }) => innerWidth === width && innerHeight === height &&
      document.querySelector(".workspace").clientWidth === width, { width, height });
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  })));
}
async function savePair(a, b, label) {
  const left = path.join(output, label + "-left.png"), right = path.join(output, label + "-right.png");
  await captureExclusive(() => Promise.all([a.screenshot({ path: left }), b.screenshot({ path: right })]));
  execFileSync("ffmpeg", ["-hide_banner", "-loglevel", "error", "-y", "-i", left, "-i", right,
    "-filter_complex", "hstack", "-frames:v", "1", "-threads", "1", path.join(output, label + ".png")]);
  fs.rmSync(left); fs.rmSync(right);
}
function recorder(a, b) {
  let finished = false, index = 0;
  const started = performance.now(), times = [];
  const capture = (async () => {
    while (!finished) {
      const now = performance.now();
      const stem = String(index++).padStart(5, "0");
      await captureExclusive(() => Promise.all([[a, "-left"], [b, "-right"]].map(([p, side]) =>
        p.screenshot({ path: path.join(frames, stem + side + ".jpg"), type: "jpeg", quality: 65 }))));
      times.push({ stem, at: now - started });
      await wait(420);
    }
  })();
  return async () => { finished = true; await capture; fs.writeFileSync(path.join(output, "frames.json"), JSON.stringify(times)); };
}
function processSampler(servers) {
  const maxima = Object.fromEntries(Object.keys(servers).map(key => [key, { rss_kib: 0, cpu_percent_sum: 0, processes: 0 }]));
  const timer = setInterval(() => {
    const rows = execFileSync("ps", ["-axo", "pid=,ppid=,rss=,%cpu="], { encoding: "utf8" }).trim().split("\n")
      .map(line => line.trim().split(/\s+/).map(Number));
    for (const [key, device] of Object.entries(servers)) {
      const family = new Set([device.child.pid]);
      for (let since = 0; since !== family.size;) {
        since = family.size;
        for (const [pid, parent] of rows) if (family.has(parent)) family.add(pid);
      }
      const descendants = rows.filter(([pid]) => family.has(pid));
      maxima[key].processes = Math.max(maxima[key].processes, descendants.length);
      maxima[key].rss_kib = Math.max(maxima[key].rss_kib, descendants.reduce((sum, row) => sum + row[2], 0));
      maxima[key].cpu_percent_sum = Math.max(maxima[key].cpu_percent_sum, descendants.reduce((sum, row) => sum + row[3], 0));
    }
  }, 300);
  return () => { clearInterval(timer); return maxima; };
}
async function scanPayload(device, task) {
  const params = new URLSearchParams({ id: task.id, generation: task.generation });
  const get = (suffix = "") => device.request("/api/preflight?" + params + suffix);
  const done = (await until(get, r => r.json?.state === "ready", "verified discovery manifest", 90000)).json;
  const rows = done.files.slice();
  for (let offset = rows.length; offset < done.file_count; offset += 50)
    rows.push(...(await get("&section=files&offset=" + offset)).json.rows);
  return { ...done, rows };
}
const expected = [
  "draft café.docx", "late.PDF", "open.odt", "sheet.xlsx", "slides.PpTx",
  ...Array.from({ length: 61 }, (_, i) => "review " + String(i).padStart(2, "0") + ".txt"),
];
function assertDocuments(scan) {
  assert.equal(scan.scope.partial, false);
  assert(scan.examined > 100000);
  assert.equal(scan.file_count, expected.length + 9);
  const actual = scan.rows.filter(row => row.path.includes("/z_late/")).map(row => path.basename(row.path));
  assert.deepEqual(actual.sort(), expected.slice().sort());
  assert.equal(new Set(scan.rows.map(row => row.path)).size, scan.file_count);
}

module.exports = { fixture, wait, until, click, shell, shellInput, command, waitLine, latency, navLatency, savePair, sameSize };

if (require.main === module) (async () => {
  let base, candidate, browser, stopRecording, stopSampler;
  try {
    [base, candidate] = await Promise.all([fixture(baselineRoot), fixture(".")]);
    browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined, args: ["--no-sandbox"] });
    const l = await browser.newPage({ viewport: { width: 1280, height: 800 } });
    const r = await browser.newPage({ viewport: { width: 1280, height: 800 } });
    const errors = [];
    for (const p of [l, r]) {
      p.on("pageerror", e => errors.push(e.message));
      await p.addInitScript(() => {
        window.longTasks = [];
        performance.setResourceTimingBufferSize(10000);
        new PerformanceObserver(list => window.longTasks.push(...list.getEntries().map(item => item.duration)))
          .observe({ type: "longtask", buffered: true });
      });
    }
    for (const [p, dev, native] of [[l, base, false], [r, candidate, true]]) {
      await p.goto(dev.info.url + "/?token=" + dev.info.token);
      await p.getByText("USB connected", { exact: false }).first().waitFor();
      await click(p, "Power"); await shell(p, native);
    }
    stopSampler = processSampler({ baseline: base, candidate });
    result.measurements.idle = {
      baseline: { ...await latency(l, false, "baseline-echo", 25), navigation_ms: await navLatency(l, 20) },
      candidate: { ...await latency(r, true, "candidate-echo", 25), navigation_ms: await navLatency(r, 20) },
    };
    result.measurements.idle_processes = stopSampler(); stopSampler = null;
    note("Idle measurements", result.measurements.idle);

    stopRecording = recorder(l, r);
    // The same bytes expose the baseline's flattened carriage returns and CSI.
    await Promise.all([command(l, false, "printf 'REDRAW abc\\rREDRAW ok\\033[K\\n'"),
      command(r, true, "printf 'REDRAW abc\\rREDRAW ok\\033[K\\n'")]);
    await waitLine(r, true, "REDRAW ok");
    assert(!(await r.evaluate(grid)).lines.includes("REDRAW abc"));
    await pause(l, 900);
    await savePair(l, r, "01-terminal-1280");
    await sameSize(l, r, 800, 800);
    await savePair(l, r, "02-terminal-800");

    // Native readline moves the cursor and inserts in the middle of the remote line.
    const input = shellInput(r, true);
    await input.focus();
    await r.keyboard.type("echo AC");
    await r.keyboard.press("ArrowLeft");
    const beforeEdit = await until(() => r.evaluate(grid), snap => {
      const line = snap.lines.find(line => line.endsWith("echo AC"));
      return line && snap.x === line.length - 1;
    }, "native cursor moved left");
    await r.keyboard.type("B");
    await until(() => r.evaluate(grid), snapshot => snapshot.lines.some(line => line.endsWith("echo ABC")), "native line insertion");
    const afterEdit = await r.evaluate(grid);
    assert.equal(afterEdit.x, beforeEdit.x + 1);
    await click(r, "Basic"); await click(r, "Terminal"); await click(r, "Power");
    await input.press("Enter");
    await waitLine(r, true, "ABC");
    await input.press("ArrowUp");
    await input.press("Enter");
    await r.waitForFunction(() => {
      const b = activeTab().term.buffer.active;
      return Array.from({ length: b.length }, (_, i) => b.getLine(i).translateToString(true)).filter(line => line === "ABC").length === 2;
    });
    await command(r, true, "cd /; stty size");
    await r.waitForFunction(() => {
      const t = activeTab().term, b = t.buffer.active;
      return Array.from({ length: b.length }, (_, i) => b.getLine(i).translateToString(true)).includes(t.rows + " " + t.cols);
    });
    await shell(r, true);
    await command(r, true, "echo second-session");
    await waitLine(r, true, "second-session");
    await r.getByRole("tab", { name: "Phone Shell 1", exact: true }).click();
    await command(r, true, "pwd");
    await waitLine(r, true, "/");
    await command(r, true, "printf '\\342'; sleep .08; printf '\\202\\254\\n'");
    await waitLine(r, true, "€");
    await command(r, true, "printf '\\033]52;c;SGVsbG8=\\007\\033]8;;https://example.com\\007<test-html>\\033]8;;\\007\\n'");
    await waitLine(r, true, "<test-html>");
    assert.equal(await r.locator(".phone-emulator a, test-html").count(), 0);
    const live = await r.evaluate(() => ({ id: activeTab().id, generation: activeTab().generation, offset: 0, state: "ready" }));
    assert.equal((await candidate.request("/api/terminal/output", { cursors: [live] }, { "X-Rescue-Token": "invalid" })).code, 403);
    assert.equal((await candidate.request("/api/terminal/output", { cursors: [live] }, { Origin: "http://localhost:12345" })).code, 403);
    assert.equal((await candidate.request("/api/terminal/output", { cursors: [{ ...live, generation: -1 }] })).json.sessions[0].gap, true);
    await command(r, true, "yes flood-output");
    await waitLine(r, true, "flood-output");
    await input.press("Control+c");
    await r.waitForFunction(() => {
      const b = activeTab().term.buffer.active;
      return b.getLine(b.baseY + b.cursorY)?.translateToString(true).trimEnd().endsWith("$");
    });
    await command(r, true, "echo interrupted-flood");
    await waitLine(r, true, "interrupted-flood");
    note("Native edit, history, resize, independent cwd, Unicode, hostile output, stale output, Ctrl+C during flood");

    await sameSize(l, r, 660, 600);
    await shell(l, false);
    for (let i = 0; i < 4; i++) await Promise.all([shell(l, false), shell(r, true)]);
    assert(await r.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    assert(await button(r, "New tab").isVisible());
    await Promise.all([l, r].map(p => p.getByRole("tab", { name: "Phone Shell 1", exact: true }).click()));
    await sameSize(l, r, 1280, 800);
    await Promise.all([click(l, "Basic"), click(r, "Basic")]);
    await click(l, "Terminal"); // Candidate drawer was opened during the round trip.
    await Promise.all([backgroundCopy(l), backgroundCopy(r)]);
    await Promise.all([base, candidate].map(d => until(
      () => d.request("/api/transfers"), x => x.json?.transfers[0]?.state === "copying", "active background copy")));
    stopSampler = processSampler({ baseline: base, candidate });
    const beforeBaseline = base.adbLog().length, beforeCandidate = candidate.adbLog().length;
    const baselineStart = performance.now(), candidateStart = performance.now();
    const requestCandidate = r.waitForResponse(response => response.url().endsWith("/api/preflight/start"));
    const finishedBaseline = l.waitForResponse(response => response.url().endsWith("/api/transfers/review"), { timeout: 130000 })
      .then(async response => ({ elapsed: performance.now() - baselineStart, log: base.adbLog().slice(beforeBaseline), data: await response.json() }));
    await Promise.all([docsReview(l), docsReview(r)]);
    const task = await (await requestCandidate).json();
    const completed = scanPayload(candidate, task).then(data => ({
      data, elapsed: performance.now() - candidateStart, log: candidate.adbLog().slice(beforeCandidate),
    }));
    await r.waitForFunction(() => scanning?.examined > 1 || review?.file_count > 0);
    const firstProgressMs = performance.now() - candidateStart;
    await savePair(l, r, "03-concurrent-1280");
    const load = await Promise.all([latency(l, false, "load-echo", 8), latency(r, true, "load-echo", 8)]);
    const underLoadNav = await Promise.all([navLatency(l, 8), navLatency(r, 8)]);
    result.measurements.concurrent = {
      baseline: { ...load[0], navigation_ms: underLoadNav[0] },
      candidate: { ...load[1], navigation_ms: underLoadNav[1] },
    };
    await sameSize(l, r, 800, 800);
    await Promise.all([click(l, "Power"), click(r, "Power")]);
    await pause(r, 500);
    await savePair(l, r, "04-power-roundtrip-800");
    await Promise.all([click(l, "Basic"), click(r, "Basic")]);
    const after = await completed;
    assertDocuments(after.data);
    await r.getByRole("heading", { name: "From your phone" }).waitFor();
    assert.equal(await r.locator(".review-disclosure.files li").count(), 50);
    await r.locator(".review-disclosure.files").getByRole("button", { name: "Next page" }).click();
    await r.getByText("slides.PpTx", { exact: true }).waitFor({ state: "attached" });
    await r.locator(".review-disclosure.files .review-file-list").evaluate(node => { node.scrollTop = node.scrollHeight; });
    await savePair(l, r, "05-documents-late-page-800");
    const before = await finishedBaseline;
    assert.equal(before.data.scope.partial, true);
    assert(!before.data.files.some(file => file.path.includes("/z_late/")));
    const discoveryCalls = log => log.map(line => JSON.parse(line)).filter(args =>
      args[0] === "-t" && ["shell", "exec-out"].includes(args[2]) && args[3] !== "-tt").length;
    note("Large Documents discovery", {
      baseline: { ms: before.elapsed, adb_transport_calls: discoveryCalls(before.log), found: before.data.files.length, coverage: before.data.scope.exclusions },
      candidate: { ms: after.elapsed, adb_transport_calls: discoveryCalls(after.log), found: after.data.file_count,
        examined: after.data.examined, exact_tail: expected.length, first_progress_ms: firstProgressMs },
    });
    result.measurements.concurrent_processes = stopSampler(); stopSampler = null;

    candidate.set({ no_typed_find: true });
    const gen = task.generation;
    const fallback = (await candidate.request("/api/preflight/start", { generation: gen, categories: ["documents"] })).json;
    assertDocuments(await scanPayload(candidate, fallback));
    note("Compatibility traversal matches fast traversal");

    // Review a small scope with a real simulator denial. Check and capture the
    // coverage notice independently of enumerated exclusions.
    candidate.set({ no_typed_find: false, partial_roots: ["/storage/emulated/0/Documents"] });
    await click(r, "Files"); await click(r, "Go to path");
    await r.getByLabel("Phone path", { exact: true }).fill("/sdcard/Documents");
    await click(r, "Review path");
    await r.getByText("Some folders couldn’t be fully checked", { exact: true }).waitFor();
    const partial = await r.evaluate(() => review);
    assert.equal(partial.coverage_count, 1);
    assert.equal((await candidate.request("/api/transfers/start", {
      generation: gen, review: partial.review, acknowledged: true,
    })).code, 400);
    await r.locator(".review-disclosure.files summary").click();
    await r.getByText("What couldn’t be checked", { exact: true }).click();
    await r.getByText("What couldn’t be checked", { exact: true }).scrollIntoViewIfNeeded();
    await savePair(l, r, "06-coverage-800");
    await sameSize(l, r, 1280, 800);
    await savePair(l, r, "07-coverage-1280");

    candidate.set({ partial_roots: [], find_delay: 12 });
    const delayed = path.join(candidate.phone, "find-pid");
    await docsReview(r);
    const pid = await until(() => fs.existsSync(delayed) && Number(fs.readFileSync(delayed)), Boolean, "active find child");
    process.kill(pid, 0);
    const cancelledAt = performance.now();
    await click(r, "Cancel scan");
    await r.locator("#scan-phase").filter({ hasText: "Scan cancelled" }).waitFor();
    await until(() => {
      try { process.kill(pid, 0); return false; } catch (error) { return error.code === "ESRCH"; }
    }, Boolean, "scanner child reaped", 3000);
    note("Cancellation reaped actual find child", { ms: performance.now() - cancelledAt });
    await savePair(l, r, "08-cancelled-1280");
    await sameSize(l, r, 800, 800);
    await savePair(l, r, "09-cancelled-800");

    await stopRecording(); stopRecording = null;
    candidate.set({ find_delay: 0, extra_storage: ["CAFE-00FF"] });
    const categories = ["documents", "photos", "videos", "audio", "backups", "downloads", "app-media"];
    const all = (await candidate.request("/api/preflight/start", { generation: gen, categories })).json;
    const allRows = await scanPayload(candidate, all);
    assert(allRows.scope.partial);
    assert(allRows.coverage.some(row => row.path === "/storage/CAFE-00FF" && row.reason === "root-unavailable"));
    const names = allRows.rows.map(row => path.basename(row.path));
    for (const name of [...expected, "diagram.png", "Trail video.mp4", "recording.ogg", "backup.ZIP",
      "untyped-download.sample", "app-media.sample"]) assert.equal(names.filter(value => value === name).length, 1);
    note("All seven categories, overlapping scopes, and an unavailable root");

    const outputCursor = await r.evaluate(() => ({ id: activeTab().id, generation: activeTab().generation,
      offset: activeTab().offset, state: activeTab().state }));
    candidate.set({ find_delay: 12, extra_storage: [] });
    fs.rmSync(delayed, { force: true });
    const retiring = (await candidate.request("/api/preflight/start", { generation: gen, categories: ["documents"] })).json;
    const retiringPID = await until(() => fs.existsSync(delayed) && Number(fs.readFileSync(delayed)), Boolean, "find on retiring generation");
    candidate.set({ visible: false });
    await until(() => candidate.state(), state => state.connection_generation !== gen, "connection retirement");
    await until(async () => {
      const query = new URLSearchParams({ id: retiring.id, generation: gen });
      return (await candidate.request("/api/preflight?" + query)).json?.state;
    }, state => state === "cancelled", "scan stopped on retired generation");
    assert.throws(() => process.kill(retiringPID, 0), { code: "ESRCH" });
    assert.equal((await candidate.request("/api/transfers/start", {
      generation: gen, review: retiring.id, acknowledged: true,
    })).code, 409);
    assert.equal((await candidate.request("/api/terminal/input", {
      id: outputCursor.id, generation: gen, data: "echo retired",
    })).code, 409);
    note("Connection retirement cancelled scan child and refused stale shell and copy admissions");

    result.measurements.browser = {};
    for (const [name, p] of [["baseline", l], ["candidate", r]]) {
      const cdp = await p.context().newCDPSession(p);
      await cdp.send("Performance.enable");
      const { metrics } = await cdp.send("Performance.getMetrics");
      result.measurements.browser[name] = await p.evaluate(() => ({
        long_tasks: window.longTasks.length, max_long_task_ms: Math.max(0, ...window.longTasks),
        resource_payload_bytes: performance.getEntriesByType("resource").reduce((sum, row) => sum + row.encodedBodySize, 0),
      }));
      result.measurements.browser[name].cdp = Object.fromEntries(metrics.filter(({ name }) =>
        ["JSHeapUsedSize", "Nodes", "TaskDuration"].includes(name)).map(({ name, value }) => [name, value]));
    }
    assert.deepEqual(errors, []);
    note("Browser qualification completed");
  } catch (error) {
    note("FAILED", { error: error.message, stack: error.stack });
    process.exitCode = 1;
  } finally {
    if (stopRecording) await stopRecording();
    if (stopSampler) stopSampler();
    await browser?.close();
    await Promise.all([base?.close(), candidate?.close()]);
  }
})();
