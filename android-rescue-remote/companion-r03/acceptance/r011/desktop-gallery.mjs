// Capture the R0.11 desktop app against simulated phones (host only):
// whole-folder download with pause and resume, folder conflict choices,
// copy and move of folders, a refused move into itself, the trash with
// Put back, a folder upload, and a session over all shared storage.
// usage: node desktop-gallery.mjs ARR_R07_SIM OUT_DIR WORK [PLAYWRIGHT_MODULE]
import { spawn } from "node:child_process";
import { mkdirSync, writeFileSync, rmSync } from "node:fs";
import { join } from "node:path";
import { createRequire } from "node:module";
import { request } from "node:http";

const [bin, out, work, pwPath] = process.argv.slice(2);
const require = createRequire(import.meta.url);
const { chromium } = require(pwPath || "playwright");
mkdirSync(out, { recursive: true });
rmSync(work, { recursive: true, force: true });
const log = [];
const shot = async (page, name, full = true) => { await page.screenshot({ path: join(out, name + ".png"), fullPage: full }); log.push(name); };
const waitText = (page, text, t = 90000) => page.waitForFunction((s) => document.body.innerText.includes(s), text, { timeout: t });
const settle = (ms = 700) => new Promise((r) => setTimeout(r, ms));
const row = (page, name) => page.locator("#live-list .file-row", { hasText: name }).first();
const open = async (page, name) => { await row(page, name).locator("button.name").click(); await settle(); };
const crumb = async (page, name) => { await page.locator("#live-crumbs button", { hasText: name }).first().click(); await settle(); };
const sims = [];
function startSim(dir, extra = []) {
  const s = spawn(bin, ["--work", dir, "--interval", "2s", "--second-offline=false", ...extra], { stdio: ["ignore", "pipe", "ignore"] });
  sims.push(s);
  return new Promise((ok) => s.stdout.on("data", (d) => ok(String(d).trim().split("\n")[0])));
}
const groupDone = (page) => page.waitForFunction(() => [...document.querySelectorAll(".transfer.group .state")].some((s) => /Done|Incomplete|Cancelled/.test(s.textContent)), null, { timeout: 90000 });

const browser = await chromium.launch();
try {
  const url = await startSim(join(work, "folders"));
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: "light" });
  const page = await ctx.newPage();
  await page.goto(url);
  await waitText(page, "Online");
  await page.locator(".device", { hasText: "Pixel test phone" }).locator(".manage-open").click();
  await waitText(page, "Changes allowed until", 60000);
  await settle(1200);
  await open(page, "DCIM");
  await row(page, "Burst").locator("input").check();
  await row(page, "Camera").locator("input").check();
  await page.locator("#live").scrollIntoViewIfNeeded();
  await shot(page, "e01-folders-selected");
  await page.locator("#live-dl").click();
  await page.waitForSelector("#ask[open]");
  await shot(page, "e02-download-folders-choice", false);
  await page.locator("#ask-ok").click();
  await page.waitForSelector(".transfer.group");
  await page.locator(".transfer.group button", { hasText: "Pause" }).first().click().catch(() => {});
  await settle(900);
  await page.locator("#live-groups").scrollIntoViewIfNeeded();
  await shot(page, "e03-folder-download-paused", false);
  await page.locator(".transfer.group button", { hasText: "Resume" }).first().click().catch(() => {});
  await groupDone(page);
  await settle(800);
  await page.locator("#live-groups").scrollIntoViewIfNeeded();
  await shot(page, "e04-folder-download-done-verified", false);
  // Copy a folder next to itself: both choices are offered.
  await page.evaluate(() => { live.sel.clear(); drawLive(); });
  await row(page, "Burst").locator("input").check();
  await page.locator("#live-copy").click();
  await page.locator("#live-paste").click();
  await page.waitForSelector("#ask[open]");
  await shot(page, "e05-copy-folder-conflict-choices", false);
  await page.locator("#ask-ok").click();
  await waitText(page, "Burst (1)", 60000).catch(() => {});
  await settle(1500);
  await crumb(page, "DCIM");
  await shot(page, "e06-folder-copied");
  // Move a folder into its own subfolder: refused, reported as incomplete.
  await page.evaluate(() => { live.sel.clear(); drawLive(); });
  await page.locator("#live-list .file-row").filter({ has: page.locator("button.name", { hasText: /^Camera$/ }) }).locator("input").check();
  await page.locator("#live-cut").click();
  await open(page, "Camera");
  await page.locator("#live-paste").click();
  await page.waitForSelector("#ask[open]");
  await page.locator("#ask-ok").click();
  await page.waitForFunction(() => document.body.innerText.includes("inside itself"), null, { timeout: 60000 });
  await page.locator("#live-groups").scrollIntoViewIfNeeded();
  await shot(page, "e07-move-into-itself-refused", false);
  // Delete to the trash, then put it back from the Trash view.
  await crumb(page, "DCIM");
  await page.evaluate(() => { live.sel.clear(); drawLive(); });
  await row(page, "Burst (1)").locator("input").check();
  await page.locator("#live-trash").click();
  await page.locator("#ask-ok").click();
  await waitText(page, "phone's trash");
  await open(page, ".Android Rescue trash");
  await page.locator("#live-list .file-row button.name").first().click();
  await settle();
  await page.locator("#live-list .file-row input").first().check();
  await shot(page, "e08-trash-put-back");
  await page.locator("#live-restore").click();
  await waitText(page, "Put back to");
  await crumb(page, "DCIM");
  await shot(page, "e09-put-back-done");
  // A folder upload with empty folders (the page's plan API, as drag and drop uses).
  const plan = await page.evaluate(async () => {
    const job = live.job;
    const files = [{ rel: "Scans/receipt-01.txt", body: "receipt" }, { rel: "Scans/2026/receipt-02.txt", body: "receipt 2" }, { rel: "notes.txt", body: "notes" }];
    const r = await fetch(`/api/live/${job}/upload-plan`, { method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ scope: "DCIM", path: "", root: "From my Mac", Dirs: ["Scans", "Scans/2026", "Empty folder"], conflict: "keep", folder: "rename",
        files: files.map((f) => ({ rel: f.rel, size: f.body.length })) }) });
    const p = await r.json();
    for (const f of files) await fetch(`/api/live/${job}/upload?tid=${p.ids[f.rel]}&size=${f.body.length}`, { method: "POST", body: f.body });
    return p.root;
  });
  await page.waitForFunction((n) => [...document.querySelectorAll(".transfer.group")].some((g) => g.innerText.includes(n) && g.innerText.includes("Done")), plan, { timeout: 60000 });
  await page.evaluate(() => liveList());
  await settle(1000);
  await open(page, plan);
  await shot(page, "e10-folder-uploaded-with-empty-folder");
  // Dark and narrow.
  const c2 = await browser.newContext({ viewport: { width: 390, height: 844 }, colorScheme: "dark" });
  const p2 = await c2.newPage();
  await p2.goto(url);
  await waitText(p2, "Manage files");
  await p2.locator(".job", { hasText: "Manage files" }).locator("button", { hasText: "Open" }).first().click();
  await waitText(p2, "Changes allowed until");
  await settle(1500);
  await shot(p2, "e11-narrow-dark-groups");
  await c2.close();
  const base = url.split("?")[0].replace(/\/$/, "");
  const cookie = (await ctx.cookies()).find((c) => c.name === "arr7");
  const post = (path, origin) => fetch(base + path, { method: "POST", headers: { Origin: origin, Cookie: `arr7=${cookie.value}` }, body: "{}" }).then((r) => r.status);
  log.push(`tree_without_token_status=${(await fetch(base + "/api/live/x/tree", { method: "POST", body: "{}" })).status}`);
  log.push(`tree_cross_origin_status=${await post("/api/live/x/tree", "https://evil.example")}`);
  log.push(`upload_plan_cross_origin_status=${await post("/api/live/x/upload-plan", "https://evil.example")}`);
  log.push(`download_tree_cross_origin_status=${await post("/api/live/x/download-tree", "https://evil.example")}`);
  const hostProbe = await new Promise((ok) => request(base + "/api/state", { headers: { Host: "evil.example", Cookie: `arr7=${cookie.value}` } },
    (r) => { r.resume(); ok(r.statusCode); }).on("error", () => ok(-1)).end());
  log.push(`foreign_host_status=${hostProbe}`);
  log.push(`a11y_unnamed_controls=${await page.$$eval("button, select, input, textarea, img", (els) =>
    els.filter((e) => e.offsetParent !== null && !(e.textContent.trim() || e.getAttribute("aria-label") || e.getAttribute("alt") || (e.labels && e.labels.length) || e.placeholder)).length)}`);
  await ctx.close();

  // All shared storage (the simulated owner chose it and approved).
  const url2 = await startSim(join(work, "shared"), ["--shared"]);
  const c3 = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: "light" });
  const p3 = await c3.newPage();
  await p3.goto(url2);
  await waitText(p3, "Online");
  await p3.locator(".device", { hasText: "Pixel test phone" }).locator(".manage-open").click();
  await waitText(p3, "All shared storage", 60000);
  await settle(1500);
  await open(p3, "Internal storage");
  await p3.locator("#live").scrollIntoViewIfNeeded();
  await shot(p3, "e12-all-shared-storage");
  await open(p3, "Android");
  await shot(p3, "e13-android-private-folders-hidden");
  const denied = await p3.evaluate(async () => (await fetch(`/api/live/${live.job}/list?scope=Internal%20storage&path=Android/data`)).status);
  log.push(`android_data_list_status=${denied}`);
  await c3.close();
} finally {
  await browser.close();
  for (const s of sims) s.kill("SIGINT");
}
writeFileSync(join(out, "capture-log.txt"), log.join("\n") + "\n");
console.log(log.join("\n"));
