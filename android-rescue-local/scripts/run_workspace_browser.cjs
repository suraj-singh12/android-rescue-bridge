/* Evidence runner. Run from android-rescue-local with existing Playwright and Chromium. */
const assert = require("node:assert/strict");
const { createHash } = require("node:crypto");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { spawn, execFileSync } = require("node:child_process");
const { chromium } = require("playwright");

const [referenceFile, output] = process.argv.slice(2);
if (!referenceFile || !output) throw new Error("Usage: node scripts/run_workspace_browser.cjs R3.1/index.html output-directory");
const evidence = path.resolve(output);
fs.mkdirSync(evidence, { recursive: true });
const referenceHtml = fs.readFileSync(referenceFile, "utf8");
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
const hash = bytes => createHash("sha256").update(bytes).digest("hex");
const metrics = (job) => [job.unique_saved, job.attempts.at(-1).counts.copied, job.attempts.at(-1).counts.reused];
const results = [];

async function poll(read, predicate, label, timeout = 18000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    const value = await read();
    if (predicate(value)) return value;
    await wait(90);
  }
  throw new Error("Timed out waiting for " + label);
}

async function fixture() {
  const scratch = fs.mkdtempSync(path.join(os.tmpdir(), "rescue-browser-control-"));
  const control = path.join(scratch, "ready.json");
  const log = fs.openSync(path.join(scratch, "server.log"), "w");
  const child = spawn("python3", ["-B", "scripts/workspace_browser_fixture.py", control], {
    stdio: ["ignore", log, log],
  });
  fs.closeSync(log);
  const config = await poll(() => {
    try { return JSON.parse(fs.readFileSync(control, "utf8")); } catch { return null; }
  }, Boolean, "workspace fixture");
  let transport = 1;
  let props = { "ro.product.model": "Pixel 8" };
  return {
    config,
    phone: path.join(path.dirname(config.state), "sdcard"),
    read: () => JSON.parse(fs.readFileSync(config.state)),
    set(changes) {
      if (changes.transport_id) transport = changes.transport_id;
      if (changes.props) props = { "ro.product.model": "Pixel 8", ...changes.props };
      fs.writeFileSync(config.state + ".new", JSON.stringify({ visible: true, authorized: true, props, transport_id: transport, ...changes, props }));
      fs.renameSync(config.state + ".new", config.state);
    },
    async request(uri, data) {
      const response = await fetch(config.url + uri, {
        headers: { "X-Rescue-Token": config.token, "Content-Type": "application/json" },
        ...(data === undefined ? {} : { method: "POST", body: JSON.stringify(data) }),
      });
      return { status: response.status, json: await response.json() };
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

const button = (page, name) => page.getByRole("button", { name, exact: true });
const heading = (page, name) => page.getByRole("heading", { name, exact: true }).waitFor();
const prompt = (page, kind = "Phone Shell") => page.getByRole("textbox", { name: kind + " prompt" });
const outputHas = (page, text) => page.locator("#terminal-output").filter({ hasText: text }).waitFor();
const check = (page, filename) => page.getByRole("checkbox", { name: "Select " + filename, exact: true });
const refAction = (page, act) => page.locator(`[data-act="${act}"]`).first();
const go = async (page, folder) => {
  await button(page, "Go to path").click();
  await page.getByLabel("Phone path", { exact: true }).fill(folder);
  await button(page, "Open folder").click();
};

async function refScenario(page, scenario) {
  const toggle = page.getByRole("button", { name: /Prototype controls/ });
  if (!await page.locator("#scenario-select").isVisible()) await toggle.click();
  await page.locator("#scenario-select").selectOption(scenario);
  await button(page, "Load scenario").click();
  await button(page, "Close prototype controls").click();
}
async function refEvent(page, change) {
  await page.getByRole("button", { name: /Prototype controls/ }).click();
  await page.locator("#event-select").selectOption(change);
  await button(page, "Apply event").click();
  await button(page, "Close prototype controls").click();
}
async function shell(page, kind = "Phone Shell", reference = false) {
  await button(page, "New tab").click();
  await button(page, kind).click();
  if (kind === "Mac ADB" && !reference) {
    await page.getByRole("checkbox", { name: /explicit authorization/ }).check();
    await button(page, "Open Mac ADB").click();
  }
  await page.getByRole("dialog").waitFor({ state: "hidden" });
  await prompt(page, kind).waitFor();
}
async function command(page, text, kind = "Phone Shell") {
  await prompt(page, kind).fill(text);
  await prompt(page, kind).press("Enter");
}
async function accept(page) {
  const legacyPermission = page.getByRole("checkbox", { name: /permission to copy these files/ });
  if (await legacyPermission.isVisible()) await legacyPermission.check();
  await button(page, "Start copy").click();
}
async function appReview(page, count) {
  await button(page, "Review " + count + (count === 1 ? " file" : " files")).click();
  await heading(page, "From your phone");
}
async function referenceReview(page) {
  await page.locator('.selection-bar [data-act="review"]').click();
  await heading(page, "Review your selection");
}

function recordComparison(left, right, outputDir, width) {
  const images = path.join(outputDir, "continuous-frames");
  fs.mkdirSync(images, { recursive: true });
  let stop = false;
  const times = [];
  const loop = (async () => {
    while (!stop) {
      const index = String(times.length).padStart(5, "0");
      const format = { type: "jpeg", quality: 68, timeout: 12000 };
      const start = Date.now();
      await Promise.all([left.screenshot({ ...format, path: path.join(images, "l" + index + ".jpg") }),
        right.screenshot({ ...format, path: path.join(images, "r" + index + ".jpg") })]);
      times.push(start);
      await wait(Math.max(0, 250 - (Date.now() - start)));
    }
  })();
  loop.catch(() => {});
  return async () => {
    stop = true;
    await loop;
    for (const side of ["l", "r"]) {
      const concat = times.map((time, i) => "file '" + side + String(i).padStart(5, "0") + ".jpg'\nduration " +
        Math.max(.04, ((times[i + 1] || time + 500) - time) / 1000).toFixed(3)).join("\n");
      fs.writeFileSync(path.join(images, side + ".txt"), concat + "\n");
    }
    const movie = path.join(outputDir, "D7.3 comparison walkthrough.mp4");
    execFileSync("ffmpeg", ["-hide_banner", "-loglevel", "error", "-y", "-f", "concat", "-safe", "0", "-i", path.join(images, "l.txt"),
      "-f", "concat", "-safe", "0", "-i", path.join(images, "r.txt"), "-filter_complex", "hstack=inputs=2,format=yuv420p",
      "-c:v", "libx264", "-crf", "25", "-preset", "fast", "-movflags", "+faststart", movie], { stdio: "inherit" });
    fs.rmSync(images, { recursive: true, force: true });
    return { frames: times.length, width: width * 2, height: 800, seconds: (times.at(-1) - times[0]) / 1000 };
  };
}

async function runWidth(browser, width) {
  const f = await fixture();
  const context = await browser.newContext({ viewport: { width, height: 800 }, acceptDownloads: true });
  const left = await context.newPage(), app = await context.newPage();
  const errors = [], requests = [], checkpoints = [];
  app.setDefaultTimeout(20000); left.setDefaultTimeout(14000);
  app.on("pageerror", error => errors.push(error.message));
  app.on("request", request => { if (!request.url().startsWith(f.config.url) && !request.url().startsWith("blob:")) requests.push(request.url()); });
  app.on("console", message => {
    if (message.type() === "error" && !/status of (400|409)\b/.test(message.text())) errors.push(message.text());
  });
  const snapshot = async name => {
    for (const [side, page] of [["reference", left], ["application", app]]) {
      await page.screenshot({ path: path.join(evidence, `${width}-${name}-${side}.png`) });
    }
    assert(await app.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    checkpoints.push(name);
  };
  let finishRecording, transport = 1;
  const write = changes => f.set({ transport_id: transport, ...changes });
  const cfg = f.config;
  const camera = path.join(f.phone, "DCIM", "Camera");
  const fileNames = ["Alpine morning.jpg", "Lake at dusk.jpg", "Trail video.mp4"];
  const cameraPayload = Object.fromEntries(fileNames.map(name => [name, fs.readFileSync(path.join(camera, name))]));
  const getJob = async id => (await f.request("/api/transfers?id=" + id)).json;
  const jobs = async () => (await f.request("/api/transfers")).json.transfers;
  const checkpointFile = path.join(path.dirname(cfg.state), "copy-checkpoint.json");
  const copyCheckpoint = name => poll(() => {
    try { return JSON.parse(fs.readFileSync(checkpointFile, "utf8")); } catch { return null; }
  }, value => value?.file === name && value.bytes > 0 && value.bytes < value.size, "partial bytes for " + name);
  const currentJob = async () => (await jobs()).find(job => job.scope.mode === "case");
  const selectPrimary = () => app.getByRole("button", { name: /SIMULATOR-001/ }).first().click();
  const status = () => app.locator("#connection-status").innerText();

  try {
    write({ visible: false });
    await left.setContent(referenceHtml);
    await refScenario(left, "usb");
    await app.goto(cfg.url + "/?token=" + cfg.token);
    await heading(app, "Connect your Android phone");
    await snapshot("01-connect");
    write({ authorized: false });
    await refEvent(left, "connect");
    await heading(app, "Approve connection on your phone");
    await snapshot("02-usb-approval");
    write({ second_device: true });
    await heading(app, "Choose your Android phone");
    assert(await app.getByRole("button", { name: /SIMULATOR-002/ }).isVisible());
    write({ second_device: false, denied: ["/storage/emulated/0/Documents/report.txt"] });
    await selectPrimary();
    await heading(app, "Your phone is ready");
    await refEvent(left, "approve");
    await heading(left, "Your phone is ready");
    await snapshot("03-ready");
    await Promise.all([button(app, "Quick Rescue").click(), button(left, "Quick Rescue").click()]);
    await heading(app, "Choose what to rescue");
    await snapshot("04-categories");
    await app.getByRole("checkbox", { name: /Downloads/ }).check();
    await button(app, "Review selection").click();
    await heading(app, "From your phone");
    assert(await button(app, "Start copy").isDisabled());
    await button(app, "Cancel").click();

    await button(app, "Files").click();
    await go(app, "/sdcard/Documents");
    assert(await check(app, "report.txt").isDisabled());
    await go(app, "/sdcard/DCIM");
    await check(app, "Outside the camera.jpg").check();
    await button(app, "Camera").click();
    await check(app, fileNames[0]).waitFor();
    await refScenario(left, "modes");
    await button(app, "Terminal").click();
    await shell(app);
    await command(app, "cd /sdcard/DCIM/Camera");
    await command(app, "pwd");
    await outputHas(app, "/storage/emulated/0/DCIM/Camera");
    const filter = app.getByRole("searchbox", { name: "Filter current folder" });
    await filter.fill("Alpine");
    const selectAll = app.getByRole("switch", { name: "Select all visible items" });
    await selectAll.press("Space");
    assert(await check(app, fileNames[0]).isChecked());
    await selectAll.press("Space");
    assert(!await check(app, fileNames[0]).isChecked());
    await filter.fill("");
    await check(app, fileNames[0]).focus();
    await check(app, fileNames[0]).press("Space");
    await check(app, fileNames[0]).press("Shift+ArrowDown");
    assert(await check(app, fileNames[0]).isChecked() && await check(app, fileNames[1]).isChecked());
    const trailRow = app.locator("tr", { has: check(app, fileNames[2]) }).getByText(fileNames[2], { exact: true });
    await trailRow.click({ modifiers: ["Meta"] });
    assert(await check(app, fileNames[2]).isChecked());
    await trailRow.click({ modifiers: ["Meta"] });
    assert(!await check(app, fileNames[2]).isChecked());
    await button(app, "View selection").click();
    assert(await app.getByRole("dialog").getByText("Outside the camera.jpg", { exact: true }).isVisible());
    await app.getByRole("button", { name: "Remove Outside the camera.jpg", exact: true }).click();
    await button(app, "Close dialog").click();
    await snapshot("05-files-selection-and-dock");

    if (width === 1280 && process.env.RECORD_WORKSPACE !== "0") finishRecording = recordComparison(left, app, evidence, width);
    await appReview(app, 2); await referenceReview(left);
    await snapshot("06-review");
    const legacyPermission = app.getByRole("checkbox", { name: /permission to copy these files/ });
    if (await legacyPermission.isVisible()) await legacyPermission.check();
    await button(app, "Change destination").click();
    await app.getByLabel("Mac output folder", { exact: true }).fill(path.dirname(cfg.mac) + "/Reviewed to Mac");
    await button(app, "Review new destination").click();
    await heading(app, "From your phone");
    assert(await button(app, "Start copy").isDisabled());
    assert((await app.locator(".destination-path").innerText()).includes("Reviewed to Mac"));
    write({ hold_file: fileNames[1] });
    fs.rmSync(checkpointFile, {force:true});
    await accept(app);
    await copyCheckpoint(fileNames[1]);
    await accept(left);
    await snapshot("07-copy-progress");
    await Promise.all([command(app, "sleep 60"), command(left, "sleep 60")]);
    await outputHas(app, "sim-sleep-started");
    await Promise.all([prompt(app).fill("echo must-stay-pending"), prompt(left).fill("echo must-stay-pending")]);
    await button(app, "Files").click();
    await filter.fill("Lake");
    const dock = app.getByRole("separator", { name: "Terminal dock height" });
    const dockBefore = Number(await dock.getAttribute("aria-valuenow"));
    await dock.press("ArrowUp");
    const dockAfter = Number(await dock.getAttribute("aria-valuenow"));
    assert(dockAfter > dockBefore);
    await Promise.all([button(app, "Power").click(), button(left, "Power").click()]);
    assert(await app.getByRole("navigation", { name: "Basic workspace" }).isHidden());
    assert.equal(await prompt(app).inputValue(), "echo must-stay-pending");
    assert(!((await app.locator("#terminal-transcript").innerText()).includes("must-stay-pending")));
    const css = await prompt(app).evaluate(element => {
      const style = getComputedStyle(element);
      return [style.borderBottomWidth, style.backgroundColor, element.getAttribute("placeholder")];
    });
    assert.deepEqual(css, ["0px", "rgba(0, 0, 0, 0)", null]);
    await snapshot("08-power-running");
    await Promise.all([button(app, "Basic").click(), button(left, "Basic").click()]);
    assert.equal(await prompt(app).inputValue(), "echo must-stay-pending");
    assert.equal(await filter.inputValue(), "Lake");
    assert.equal(Number(await dock.getAttribute("aria-valuenow")), dockAfter);
    assert(await app.getByRole("navigation", { name: "Folder breadcrumb" }).getByText("Camera").isVisible());
    const held = await currentJob();
    assert(["checking", "copying"].includes(held.state));
    await prompt(app).press("Escape");
    assert.equal(await app.evaluate(() => document.activeElement.getAttribute("role")), "tab");
    await shell(app);
    await command(app, "pwd");
    await outputHas(app, "/storage/emulated/0");
    await app.getByRole("tab", { name: "Phone Shell 1", exact: true }).click();
    await prompt(app).press("Control+c");
    await outputHas(app, "^C");
    assert.equal(await prompt(app).inputValue(), "");
    await app.getByRole("tab", { name: "Phone Shell 2", exact: true }).click();
    assert(!(await app.locator("#terminal-transcript").innerText()).includes("^C"));
    await app.locator("#terminal-output").focus();
    await app.keyboard.type("pwX"); await app.keyboard.press("Backspace");
    await app.keyboard.type("d"); await app.keyboard.press("Enter");
    await poll(() => app.locator("#terminal-transcript").innerText(),
      text => (text.match(/\n\/storage\/emulated\/0\n/g) || []).length >= 2, "interactive character editing");
    assert(["checking", "copying"].includes((await currentJob()).state));
    write({});
    await poll(() => getJob(held.id), job => job.state === "complete", "uninterrupted copy");
    await Promise.all([button(app, "Power").click(), button(left, "Power").click()]);
    await Promise.all([shell(app, "Mac ADB"), shell(left, "Mac ADB", true)]);
    await Promise.all([
      command(app, `pull "/sdcard/DCIM/Camera/Alpine morning.jpg" "${cfg.mac}/"`, "Mac ADB"),
      command(left, 'pull "/sdcard/DCIM/Camera/Alpine morning.jpg" "~/Downloads/Android Rescue/"', "Mac ADB"),
    ]);
    await heading(app, "Review your selection");
    await accept(app);
    await outputHas(app, "Recorded in Transfers.");
    assert(fs.readFileSync(path.join(cfg.mac, fileNames[0])).equals(cameraPayload[fileNames[0]]));
    const mac = (await jobs()).find(job => job.scope.mode === "mac");
    assert.equal((await getJob(mac.id)).files[0].result.receipt.sha256, hash(cameraPayload[fileNames[0]]));
    await snapshot("09-power-mac-adb");
    await command(app, `pull "/sdcard/DCIM/Camera/Alpine morning.jpg" "${cfg.mac}/"`, "Mac ADB");
    await heading(app, "Review your selection");await accept(app);
    await app.getByRole("status").filter({ hasText: "already exists" }).waitFor();
    await button(app, "Close dialog").click();
    await command(app, `pull "/system/private" "${cfg.mac}/"`, "Mac ADB");
    await heading(app, "Review your selection");
    assert(await button(app, "Start copy").isDisabled());
    await button(app, "Close dialog").click();
    await command(app, "adb -s different shell", "Mac ADB");
    await outputHas(app, 'Use pull');
    await Promise.all([button(app, "Basic").click(), button(left, "Basic").click()]);
    await Promise.all([button(app, "Transfers").click(), button(left, "Transfers").click()]);
    await app.getByText("Pixel 8 · Mac ADB pull", { exact: true }).waitFor();
    await snapshot("10-transfers");

    for (const corrupt of [false, true]) {
      await refScenario(left, corrupt ? "corrupt" : "drop");
      await button(app, "Files").click();
      await filter.fill("");
      await selectAll.check();
      await appReview(app, 3);
      await referenceReview(left);
      write({ hold_file: fileNames[2] });
      fs.rmSync(checkpointFile, {force:true});
      await accept(app);
      const checkpoint = await copyCheckpoint(fileNames[2]);
      await accept(left);
      const before = await currentJob();
      assert.equal(before.unique_saved, 2);
      const old = await getJob(before.id);
      const original = path.join(old.scope.destination, old.files[0].result.local_rel);
      if (corrupt) {
        const contents = fs.readFileSync(original);
        contents[0] ^= 255;
        fs.writeFileSync(original, contents);
        assert.notEqual(hash(contents), old.files[0].result.receipt.sha256);
      }
      if (!await app.locator("#terminal").isVisible()) await button(app, "Terminal").click();
      await shell(app);
      await command(app, "pwd");
      await outputHas(app, "/storage/emulated/0");
      await prompt(app).fill("echo never-replay");
      if (!await left.locator("#terminal").isVisible()) await button(left, "Terminal").click();
      await shell(left, "Phone Shell", true);
      await command(left, "pwd");
      await left.locator("#saved-metric").filter({ hasText: /^2$/ }).waitFor();
      const liveCount = await app.getByRole("tab").count();
      write({ visible: false });
      await refEvent(left, "disconnect");
      await heading(app, "Interrupted — phone disconnected");
      assert(await button(app, "Resume copy").isDisabled());
      await prompt(app).waitFor({ state: "hidden" });
      assert(!(await app.locator("#terminal-transcript").innerText()).includes("never-replay"));
      await snapshot(corrupt ? "14-corrupt-disconnected" : "11-disconnected");
      transport++;
      write({ props: { "ro.serialno": "WRONG-PHONE" } });
      await refEvent(left, "wrong");
      await app.getByText("Different phone refused", { exact: true }).first().waitFor();
      assert(await button(app, "Resume copy").isDisabled());
      assert.equal((await f.request("/api/transfers/resume", { id: before.id, generation: (await f.request("/api/state")).json.connection_generation })).status, 409);
      transport++;
      write({ props: {} });
      await refEvent(left, "reconnect");
      await app.getByText("Same phone verified", { exact: true }).waitFor();
      assert.equal(await app.getByRole("tab").count(), liveCount);
      await heading(left, "Interrupted — phone disconnected");
      await poll(() => button(left, "Resume copy").isEnabled(), Boolean, "prototype reconnection");
      if (corrupt) await refEvent(left, "corrupt");
      await snapshot(corrupt ? "15-corrupt-recovery-ready" : "12-recovery-ready");
      await shell(app);
      await command(app, "pwd");
      await outputHas(app, "/storage/emulated/0");
      await shell(left, "Phone Shell", true);
      await Promise.all([button(app, "Resume copy").click(), button(left, "Resume copy").click()]);
      const result = await poll(() => getJob(before.id), job => job.state === "complete", "explicit resume");
      const count = corrupt ? [3, 2, 1] : [3, 1, 2];
      assert.deepEqual(metrics(result), count);
      assert.deepEqual(result.attempts.map(attempt => attempt.state), ["interrupted", "complete"]);
      for (const file of result.files) {
        const name = path.basename(file.path);
        const saved = path.join(result.scope.destination, file.result.local_rel);
        const bytes = fs.readFileSync(saved), receipt = file.result.receipt;
        assert(bytes.equals(cameraPayload[name]));
        assert.equal(receipt.sha256, hash(bytes)); assert.equal(receipt.size, bytes.length);
      }
      await Promise.all([heading(app, "Copy complete"), heading(left, "Copy complete")]);
      await snapshot(corrupt ? "16-corrupt-result" : "13-resume-result");
      results.push({ width, scenario: corrupt ? "corrupted recovery" : "normal recovery", checkpoint, counts: count,
        attempts: result.attempts.map(attempt => ({ state: attempt.state, counts: attempt.counts })),
        receipts: result.files.map(file => ({ name: path.basename(file.path), bytes: file.result.receipt.size,
          sha256: file.result.receipt.sha256, status: file.result.status })), wrongPhone: 409 });
    }

    if (finishRecording) { results.push({ width, movie: await finishRecording() }); finishRecording = null; }
    await button(app, "Tools").click();
    await button(app, "Advanced acquisition").click();
    await app.locator('[data-key="tool-metadata"]').click();
    await app.getByRole("checkbox", { name: /explicit authorization/ }).check();
    await button(app, "Start").click();
    await poll(async () => (await f.request("/api/state")).json.operations, ops =>
      ops.some(op => op.kind === "metadata" && op.state === "completed"), "real advanced metadata export");
    if (await app.getByRole("dialog").isVisible()) await button(app, "Close dialog").click();
    await button(app, "Files").click();
    await button(app, "Search subfolders").click();
    await app.getByLabel("File name contains").fill("Lake");
    await button(app, "Search").click();
    await app.getByText("1 result", { exact: true }).waitFor();
    await button(app, "Close results").click();
    await button(app, "Tools").click(); await button(app, "Settings").click();
    await button(app, "Disconnect phone").click();
    await button(app, "Rescue").click();
    await heading(app, "Your phone disconnected");
    transport++;
    write({ endpoint: "192.0.2.15:39111", pairing_address: "192.0.2.15:37123" });
    await button(app, "Connect over Wi-Fi").click();
    await app.getByLabel("Pairing address and port", { exact: true }).fill("192.0.2.15:37123");
    await app.getByLabel("Pairing code").fill("123456");
    await button(app, "Pair this Mac").click();
    await app.getByLabel("Connection address and port", { exact: true }).fill("192.0.2.15:39111");
    await app.getByRole("dialog").getByRole("button", { name: "Connect", exact: true }).click();
    await poll(status, text => text.includes("Wi-Fi connected"), "verified local Wi-Fi flow");
    assert.deepEqual(errors, []); assert.deepEqual(requests, []);
    assert(await app.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    results.push({ width, checkpoints, scenarios: ["USB approval", "multi-device selection", "local Wi-Fi pairing",
      "category and exact review", "denied file", "Select all visible", "keyboard range", "Command multi-select",
      "cross-folder draft", "destination invalidation", "pending input preserved", "dock resize", "Ctrl+C isolation",
      "Mac ADB receipt, collision and unsafe path", "scoped search", "advanced metadata"], consoleErrors: errors.length, externalRequests: requests.length });
    console.log(`PASS ${width}×800`);
  } catch (error) {
    await app.screenshot({ path: path.join(evidence, width + "-failure-application.png") }).catch(() => {});
    await left.screenshot({ path: path.join(evidence, width + "-failure-reference.png") }).catch(() => {});
    throw error;
  } finally {
    if (finishRecording) await finishRecording().catch(() => {});
    await context.close();
    await f.close();
  }
}
(async () => {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || "/usr/bin/chromium", args: ["--no-sandbox"] });
  try {
    for (const width of (process.env.WORKSPACE_WIDTHS || "1280,800").split(",").map(Number)) await runWidth(browser, width);
    fs.writeFileSync(path.join(evidence, "browser-results.json"), JSON.stringify(results, null, 2) + "\n");
  } finally { await browser.close(); }
})().catch(error => { console.error(error); process.exitCode = 1; });
