// Real desktop browser against a disposable, authorized local ADB fixture.
const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const { createHash } = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");
const { fixture, until } = require("./browser_fixture.cjs");

const output = path.resolve(process.argv[2] || "/tmp/rescue-browser-regression");
const stamp = "2026-12-12 22:49:19.775999947 +0530";
const digest = bytes => createHash("sha256").update(bytes).digest("hex");
const canonical = relative => "/storage/emulated/0/" + relative;
const button = (page, name) => page.getByRole("button", { name, exact: true });
const click = (page, name) => button(page, name).or(page.getByRole("menuitem", { name, exact: true })).click();
const checkbox = (page, name) => page.getByRole("checkbox", { name, exact: true });

async function newest(device, mode, previous = null) {
  return until(async () => (await device.request("/api/transfers?compact=1")).json.transfers
    .find(row => row.scope.mode === mode), job => job && job.id !== previous, mode + " was admitted");
}

async function completed(device, id, sources, state = "complete") {
  const job = await until(async () => (await device.request("/api/transfers?id=" + id)).json,
    value => ["complete", "failed", "partial"].includes(value.state), "durable copy result", 30000);
  assert.equal(job.state, state, JSON.stringify(job));
  assert.equal(job.unique_saved, sources.size);
  for (const row of job.files) {
    const bytes = sources.get(row.path);
    assert(bytes, "copy outside the approved selection: " + row.path);
    assert.deepEqual(fs.readFileSync(path.join(job.scope.destination, row.result.local_rel)), bytes);
    assert.equal(row.result.receipt.sha256, digest(bytes));
    assert.equal(row.result.receipt.size, bytes.length);
    assert.equal(row.result.local_integrity, "verified");
    if (bytes.length > 8 * 1024 * 1024) {
      assert.equal(row.modified, stamp);
      assert.equal(row.result.comparison, "locally-verified");
    } else {
      assert.equal(row.result.comparison, "source-verified");
      assert.equal(row.result.remote_sha256, digest(bytes));
    }
  }
}

function seed(device) {
  const alpha = "Music/Alpha", beta = "Music/Beta";
  const large = beta + "/Field recording.mp3", small = alpha + "/Track 00.mp3";
  const largeBytes = Buffer.alloc(23131228, "Android metadata regression fixture\n");
  const put = (relative, data) => {
    const file = path.join(device.phone, "sdcard", relative);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, data);
    return file;
  };
  for (let index = 0; index < 51; index++) {
    put(alpha + "/Track " + String(index).padStart(2, "0") + ".mp3", "fixture " + index);
  }
  put(beta + "/Outside audio.txt", "outside the active category");
  const source = put(large, largeBytes);
  execFileSync("python3", ["-c", "import os,sys; os.utime(sys.argv[1], ns=(0,1797095959775999947))", source]);
  return { large, small, put, largeBytes };
}

async function checkFooter(page, toggle) {
  const label = toggle.locator("..");
  assert.equal((await label.innerText()).trim(), "Select All");
  const track = await label.locator(".select-all-track").boundingBox();
  const review = await button(page, "Review selection").boundingBox();
  assert(track.x < review.x && Math.abs(track.y + track.height / 2 - review.y - review.height / 2) < 2);
  assert(review.y + review.height <= page.viewportSize().height);
  assert(await page.evaluate(() => $("content").scrollWidth <= $("content").clientWidth));
}

async function checkFiles(page) {
  await click(page, "Files");
  await checkbox(page, "Select Download").check();
  await click(page, "DCIM");
  await checkbox(page, "Select Outside the camera.jpg").check();
  await click(page, "Camera");
  await checkbox(page, "Select Alpine morning.jpg").waitFor();
  const toggle = checkbox(page, "Select all visible items");
  const filter = page.getByRole("searchbox", { name: "Filter current folder" });
  await filter.fill("jpg");
  await toggle.press("Space");
  await checkbox(page, "Select Lake at dusk.jpg").uncheck();
  assert(await toggle.evaluate(el => el.indeterminate));
  await checkFooter(page, toggle);
  await page.screenshot({ path: path.join(output, "files-switch.png") });
  await click(page, "View selected");
  const list = page.getByRole("region", { name: "Selected items" });
  assert(await list.isVisible());
  assert.equal(await page.getByRole("dialog").count(), 0);
  assert.equal(await list.getByRole("checkbox").count(), 3);
  await page.screenshot({ path: path.join(output, "files-selected.png") });
  await page.setViewportSize({ width: 660, height: 600 });
  await page.getByRole("combobox", { name: "Sort" }).selectOption("size");
  assert(await page.evaluate(() => $("content").scrollWidth <= $("content").clientWidth));
  await page.screenshot({ path: path.join(output, "files-selected-compact.png") });
  const selectedFilter = page.getByRole("searchbox", { name: "Filter this list" });
  await selectedFilter.fill("Download");
  assert.equal(await list.getByRole("checkbox").count(), 1);
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"], { origin: new URL(page.url()).origin });
  await click(page, "Copy path");
  assert.equal(await page.evaluate(() => navigator.clipboard.readText()), canonical("Download"));
  await list.getByRole("checkbox").press("Space");
  assert.equal(await list.getByRole("checkbox").count(), 0);
  await click(page, "Back to folder");
  assert.equal(await filter.inputValue(), "jpg");
  assert(await checkbox(page, "Select Alpine morning.jpg").isChecked());
  assert(!(await checkbox(page, "Select Lake at dusk.jpg").isChecked()));
  await checkFooter(page, toggle);
  await page.screenshot({ path: path.join(output, "files-compact.png") });
  await click(page, "View selected");
  await selectedFilter.fill("Alpine");
  const request = page.waitForRequest(req => new URL(req.url()).pathname === "/api/preflight/start");
  await click(page, "Review selection");
  assert.deepEqual((await request).postDataJSON().paths.sort(),
    [canonical("DCIM/Camera/Alpine morning.jpg"), canonical("DCIM/Outside the camera.jpg")]);
  await page.getByRole("heading", { name: "From your phone" }).waitFor();
  await click(page, "Cancel");
  assert.equal(await selectedFilter.inputValue(), "Alpine");
  await selectedFilter.fill("");
  await list.getByRole("checkbox").first().press("Space");
  await list.getByRole("checkbox").press("Space");
  assert.equal(await filter.inputValue(), "jpg");
  assert(await button(page, "Review selection").isDisabled());
  await page.setViewportSize({ width: 1280, height: 800 });
}

async function checkSelection(page, device) {
  await click(page, "Rescue");
  await click(page, "Quick Rescue");
  await page.getByRole("checkbox", { name: /Audio/ }).check();
  await click(page, "Discover files");
  const selectAll = checkbox(page, "Select all discovered matches");
  await selectAll.waitFor();
  const offset = device.adbLog().length;
  const selected = async count => until(() => page.evaluate(() => catalogDraft.page.selected),
    value => value === count, count + " unique files selected");
  const allCount = await page.evaluate(() => catalogDraft.page.count);
  assert.equal(allCount, 53);
  assert.equal(await button(page, "Select all results").count(), 0);
  assert.equal(await button(page, "Clear all selections").count(), 0);
  await click(page, "Primary storage");
  await click(page, "Music");
  await click(page, "Alpha");
  await click(page, "Select files on this page");
  await selected(50);
  assert.equal(await selectAll.evaluate(el => el.indeterminate), true);
  assert.equal(await selectAll.getAttribute("aria-checked"), "mixed");
  await click(page, "Next page");
  await click(page, "Select matches in this folder");
  await selected(51);
  await click(page, "Up one folder");
  await click(page, "Beta");
  await checkbox(page, "Select Field recording.mp3").check();
  await selected(52);
  assert.equal(await selectAll.evaluate(el => el.indeterminate), true);
  await checkFooter(page, selectAll);
  await page.screenshot({ path: path.join(output, "select-all-switch.png") });
  await click(page, "View selected");
  await page.locator("[data-catalog-file]").first().waitFor();
  await page.waitForFunction(() => !catalogDraft.busy);
  assert.equal(await page.getByRole("dialog").count(), 0);
  await checkFooter(page, selectAll);
  await page.screenshot({ path: path.join(output, "rescue-selected.png") });
  await click(page, "Matching folders");
  await page.waitForFunction(() => !catalogDraft.busy);

  await page.setViewportSize({ width: 660, height: 600 });
  await page.getByRole("searchbox", { name: "Filter this list" }).fill("recording");
  await until(() => page.evaluate(() => catalogDraft.query), value => value === "recording", "list filter");
  await page.waitForFunction(() => !catalogDraft.busy);
  await checkFooter(page, selectAll);
  await page.screenshot({ path: path.join(output, "rescue-compact.png") });
  await selectAll.focus();
  await page.keyboard.press("Space");
  await selected(allCount);
  assert(await selectAll.isChecked());
  assert.equal(await selectAll.evaluate(el => el.indeterminate), false);
  assert.equal(await selectAll.evaluate(el => document.activeElement === el), true);
  await page.keyboard.press("Space");
  await selected(0);
  assert.equal(await selectAll.isChecked(), false);
  assert.equal(await selectAll.evaluate(el => el.indeterminate), false);
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  assert(!device.adbLog().slice(offset).some(line => /scope-v2|[" ]find /.test(line)));

  await checkbox(page, "Select Field recording.mp3").check();
  await click(page, "Up one folder");
  await click(page, "Alpha");
  await checkbox(page, "Select Track 00.mp3").check();
  await selected(2);
  await page.setViewportSize({ width: 1280, height: 800 });
}

async function checkNativeShell(page) {
  await click(page, "Terminal");
  await click(page, "Power");
  await click(page, "New tab");
  await click(page, "Phone Shell");
  await page.waitForFunction(() => activeTab()?.liveOutput && activeTab().offset > 0);
  const input = page.getByRole("textbox", { name: "Phone Shell input" });
  await input.focus();
  await page.keyboard.type("echo native-shell-proof");
  const tabId = await page.evaluate(() => activeTab().id);
  await click(page, "Basic");
  assert.equal(await page.evaluate(() => catalogDraft.page.selected), 2);
  await click(page, "Power");
  assert.equal(await page.evaluate(() => activeTab().id), tabId);
  await input.press("Enter");
  await page.waitForFunction(() => {
    const buffer = activeTab().term.buffer.active;
    return Array.from({ length: buffer.length }, (_, i) => buffer.getLine(i).translateToString().trim())
      .includes("native-shell-proof");
  });
  await click(page, "Basic");
  await click(page, "Terminal");
}

async function checkMac(page, device, large, bytes) {
  await click(page, "Power");
  await click(page, "New tab");
  await click(page, "Mac ADB");
  const answer = page.getByRole("textbox", { name: "Mac ADB confirmation" });
  const send = async (field, value) => { await field.fill(value); await field.press("Enter"); };
  await send(answer, "yes");
  const prompt = page.getByRole("textbox", { name: "Mac ADB prompt" });
  const line = 'pull "/sdcard/' + large + '" "' + device.info.mac + '/"';
  await send(prompt, line);
  const transcript = page.locator("#terminal-transcript");
  await transcript.filter({ hasText: "Proceed with copy? [y/N]" }).waitFor();
  assert(!(await transcript.textContent()).includes("permission to copy this file"));
  await send(answer, "");
  await transcript.filter({ hasText: "Copy cancelled." }).waitFor();
  assert.equal(fs.readdirSync(device.info.mac).length, 0);
  await send(prompt, line);
  await send(answer, "yes");
  const job = await newest(device, "mac");
  await completed(device, job.id, new Map([[canonical(large), bytes]]));
  await transcript.filter({ hasText: "Receipt recorded in Transfers." }).waitFor();
}

async function checkPartialCoverage(browser, device, small) {
  device.set({ extra_storage: ["CAFE-00FF"] });
  const page = await browser.newPage({ viewport: { width: 800, height: 800 } });
  try {
    await page.goto(device.info.url + "/?token=" + device.info.token);
    await click(page, "Rescue");
    await click(page, "Quick Rescue");
    await page.getByRole("checkbox", { name: /Audio/ }).check();
    await click(page, "Discover files");
    await click(page, "Primary storage");
    await click(page, "Music");
    await click(page, "Alpha");
    await checkbox(page, "Select Track 00.mp3").check();
    await click(page, "Review selection");
    await page.getByRole("heading", { name: "From your phone" }).waitFor();
    assert(await button(page, "Start copy").isDisabled());
    const start = await page.evaluate(() => ({ review: review.review, generation: review.generation }));
    assert.equal((await device.request("/api/transfers/start", start)).code, 400);
    const coverage = page.getByRole("checkbox", { name: /accept the incomplete scan/ });
    await coverage.check();
    assert(await button(page, "Start copy").isEnabled());
    const previous = await newest(device, "case");
    const request = page.waitForRequest(request => new URL(request.url()).pathname === "/api/transfers/start");
    await click(page, "Start copy");
    const payload = (await request).postDataJSON();
    assert.equal(payload.accept_partial, true);
    assert(!Object.hasOwn(payload, "acknowledged"));
    const job = await newest(device, "case", previous.id);
    await completed(device, job.id, new Map([[canonical(small), Buffer.from("fixture 0")]]), "partial");
  } finally {
    await page.close();
  }
}

(async () => {
  fs.mkdirSync(output, { recursive: true });
  let device, browser;
  try {
    device = await fixture(".", { largeCatalog: false });
    const { large, small, put, largeBytes } = seed(device);
    device.set({ metadata_shell: true });
    browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined });
    const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    await page.goto(device.info.url + "/?token=" + device.info.token);
    await checkFiles(page);
    await checkSelection(page, device);
    await checkNativeShell(page);
    put("Music/Beta/Added after discovery.mp3", "outside the immutable selection");
    await click(page, "Review selection");
    await page.getByRole("heading", { name: "From your phone" }).waitFor();
    assert.equal(await page.locator("#review-ack").count(), 0);
    assert(await button(page, "Start copy").isEnabled());
    await page.screenshot({ path: path.join(output, "simplified-review.png") });
    const request = page.waitForRequest(request => new URL(request.url()).pathname === "/api/transfers/start");
    await click(page, "Start copy");
    assert(!Object.hasOwn((await request).postDataJSON(), "acknowledged"));
    await completed(device, (await newest(device, "case")).id,
      new Map([[canonical(large), largeBytes], [canonical(small), Buffer.from("fixture 0")]]));
    await checkMac(page, device, large, largeBytes);
    await checkPartialCoverage(browser, device, small);
    await require("./check_tools.cjs")(browser, output);
    await require("./check_outbound.cjs")(browser, output);
    await require("./check_send_recovery.cjs")(browser, output);
    await require("./check_share.cjs")(browser, output);
    assert.deepEqual(errors, []);
    const evidence = { chromium: browser.version(), platform: process.platform, arch: process.arch,
      source: execFileSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" }).trim(),
      bytes: largeBytes.length, sha256: digest(largeBytes), evidence: "desktop browser with stateful ADB" };
    fs.writeFileSync(path.join(output, "browser-result.json"), JSON.stringify(evidence, null, 2) + "\n");
    console.log(JSON.stringify(evidence));
  } finally {
    await browser?.close();
    await device?.close();
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
