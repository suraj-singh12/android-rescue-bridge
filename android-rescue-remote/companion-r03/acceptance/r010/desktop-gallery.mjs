// Capture the R0.10 desktop app against a simulated phone (host only):
// live read-only browsing, preview, search, downloads with receipts, then
// a file-management session the simulated owner approves: uploads with a
// name collision, new folder, move, trash, and a declined request.
// usage: node desktop-gallery.mjs ARR_R07_SIM OUT_DIR WORK [PLAYWRIGHT_MODULE]
import { spawn } from "node:child_process";
import { mkdirSync, writeFileSync, rmSync, existsSync } from "node:fs";
import { join } from "node:path";
import { createRequire } from "node:module";
import { request } from "node:http";

const [bin, out, work, pwPath] = process.argv.slice(2);
const require = createRequire(import.meta.url);
const { chromium } = require(pwPath || "playwright");
mkdirSync(out, { recursive: true });
rmSync(work, { recursive: true, force: true });
mkdirSync(work, { recursive: true });
const allow = join(work, "ALLOW");
writeFileSync(allow, "");
const sim = spawn(bin, ["--work", work, "--interval", "2s", "--approve", allow, "--approve-delay", "6s"], { stdio: ["ignore", "pipe", "inherit"] });
const url = await new Promise((ok) => sim.stdout.on("data", (d) => ok(String(d).trim().split("\n")[0])));
const log = [];
const shot = async (page, name, full = true) => { await page.screenshot({ path: join(out, name + ".png"), fullPage: full }); log.push(name); };
const waitText = (page, text, t = 90000) => page.waitForFunction((s) => document.body.innerText.includes(s), text, { timeout: t });
const settle = (ms = 700) => new Promise((r) => setTimeout(r, ms));
const files = (page) => page.locator("#live-list .file-row");
const row = (page, name) => page.locator("#live-list .file-row", { hasText: name }).first();
const open = async (page, name) => { await row(page, name).locator("button.name").click(); await settle(); };

const browser = await chromium.launch();
try {
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: "light", deviceScaleFactor: 1 });
  const page = await ctx.newPage();
  await page.goto(url);
  await waitText(page, "Online");
  const pixel = page.locator(".device", { hasText: "Pixel test phone" });
  await shot(page, "d01-my-devices");
  // Live, read-only: the phone serves within the folders it already shares.
  await pixel.locator(".live-open").click();
  await waitText(page, "Files on Pixel test phone");
  await shot(page, "d02-live-waiting", false);
  await waitText(page, "Connected directly");
  await settle();
  await page.locator("#live").scrollIntoViewIfNeeded();
  await shot(page, "d03-live-folders-read-only");
  await open(page, "DCIM");
  await open(page, "Camera");
  await row(page, "IMG_0001.jpg").locator("input").check();
  await row(page, "IMG_0002.jpg").locator("input").check();
  await shot(page, "d04-live-folder-selection");
  await row(page, "Sunset_synthetic.png").locator("text=Preview").click();
  await page.waitForSelector("#live-preview-img:not([hidden])");
  await settle();
  await page.locator("#live-preview").scrollIntoViewIfNeeded();
  await shot(page, "d05-live-preview");
  await page.locator("#live-preview-close").click();
  await page.locator("#live-dl").click();
  await waitText(page, "verified, SHA-256");
  await page.waitForFunction(() => [...document.querySelectorAll(".transfer")].filter((t) => t.classList.contains("done")).length >= 2);
  await page.locator("#live-transfers").scrollIntoViewIfNeeded();
  await shot(page, "d06-live-downloads-receipts");
  await page.locator("#live-crumbs button", { hasText: "All folders" }).click();
  await settle();
  await page.fill("#live-q", "burst");
  await page.locator("#live-search").click();
  await waitText(page, "matches for");
  await shot(page, "d07-live-search");
  // Ask the owner to allow changes.
  await page.locator("#live-ask").click();
  await waitText(page, "Waiting for approval");
  await page.locator("#live").scrollIntoViewIfNeeded();
  await shot(page, "d08-manage-waiting-for-owner", false);
  await waitText(page, "Changes allowed until", 60000);
  await settle(1200);
  await shot(page, "d09-manage-allowed");
  await open(page, "DCIM");
  await open(page, "Camera");
  // Upload two files, one with a name that is already taken.
  const up = join(work, "upload");
  mkdirSync(up, { recursive: true });
  writeFileSync(join(up, "IMG_0001.jpg"), Buffer.alloc(900000, 7));
  writeFileSync(join(up, "Receipt_scan.pdf"), Buffer.alloc(420000, 3));
  const chooser = page.waitForEvent("filechooser");
  await page.locator("#live-up").click();
  await (await chooser).setFiles([join(up, "IMG_0001.jpg"), join(up, "Receipt_scan.pdf")]);
  await page.waitForSelector("#ask[open]");
  await shot(page, "d10-upload-name-taken", false);
  await page.locator("#ask-ok").click();
  await page.waitForFunction(() => [...document.querySelectorAll(".transfer.done")].filter((t) => t.innerText.includes("To phone")).length >= 2, null, { timeout: 60000 });
  await page.locator("#live-transfers").scrollIntoViewIfNeeded();
  await shot(page, "d11-uploads-verified");
  await page.locator("#live-mkdir").click();
  await page.fill("#ask-input", "Trip 2026");
  await shot(page, "d12-new-folder", false);
  await page.locator("#ask-ok").click();
  await waitText(page, "Created");
  await row(page, "Receipt_scan.pdf").locator("input").check();
  await page.locator("#live-cut").click();
  await open(page, "Trip 2026");
  await shot(page, "d13-move-paste-here");
  await page.locator("#live-paste").click();
  await waitText(page, "Moved 1 item");
  await row(page, "Receipt_scan.pdf").locator("input").check();
  await page.locator("#live-trash").click();
  await page.waitForSelector("#ask[open]");
  await shot(page, "d14-trash-confirm", false);
  await page.locator("#ask-ok").click();
  await waitText(page, "phone's trash");
  await page.locator("#live-crumbs button", { hasText: "DCIM" }).click();
  await settle();
  await shot(page, "d15-after-trash");
  // A read-only folder in the same session refuses changes.
  await page.locator("#live-crumbs button", { hasText: "All folders" }).click();
  await settle();
  await open(page, "Documents");
  await shot(page, "d16-read-only-folder-in-manage-session");
  // Dark and narrow.
  const c2 = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: "dark" });
  const p2 = await c2.newPage();
  await p2.goto(url);
  await waitText(p2, "Manage files");
  await p2.locator(".job", { hasText: "Manage files" }).locator("button", { hasText: "Open" }).click();
  await waitText(p2, "Changes allowed until");
  await settle(1500);
  await shot(p2, "d17-manage-dark");
  await p2.setViewportSize({ width: 390, height: 844 });
  await settle();
  await shot(p2, "d18-narrow-dark");
  await c2.close();
  // End the session and ask again; the owner declines this time.
  await page.locator("#live-close").click();
  await settle();
  rmSync(allow, { force: true });
  await pixel.locator(".manage-open").click();
  await waitText(page, "declined", 60000);
  await settle(1000);
  await page.locator("#jobs-h").scrollIntoViewIfNeeded();
  await shot(page, "d19-owner-declined");
  const unnamed = await page.$$eval("button, select, input, textarea, img", (els) =>
    els.filter((e) => e.offsetParent !== null && !(e.textContent.trim() || e.getAttribute("aria-label") || e.getAttribute("alt") || (e.labels && e.labels.length) || e.placeholder)).length);
  const base = url.split("?")[0].replace(/\/$/, "");
  log.push(`a11y_unnamed_controls=${unnamed}`);
  log.push(`upload_without_token_status=${(await fetch(base + "/api/live/x/upload?scope=DCIM&name=a", { method: "POST", body: "x" })).status}`);
  log.push(`op_without_token_status=${(await fetch(base + "/api/live/x/op", { method: "POST", body: "{}" })).status}`);
  const cookie = (await ctx.cookies()).find((c) => c.name === "arr7");
  log.push(`op_cross_origin_status=${(await fetch(base + "/api/live/x/op", { method: "POST", headers: { Origin: "https://evil.example", Cookie: `arr7=${cookie.value}` }, body: "{}" })).status}`);
  log.push(`upload_cross_origin_status=${(await fetch(base + "/api/live/x/upload?scope=DCIM&name=a", { method: "POST", headers: { Origin: "https://evil.example", Cookie: `arr7=${cookie.value}` }, body: "x" })).status}`);
  // fetch() drops a Host override; node:http sends it (DNS-rebinding probe).
  const hostProbe = await new Promise((ok) => request(base + "/api/state", { headers: { Host: "evil.example", Cookie: `arr7=${cookie.value}` } },
    (r) => { r.resume(); ok(r.statusCode); }).on("error", () => ok(-1)).end());
  log.push(`foreign_host_status=${hostProbe}`);
  log.push(`trash_kept_on_phone=${existsSync(join(work, "phone", "DCIM", ".Android Rescue trash"))}`);
  await ctx.close();
} finally {
  await browser.close();
  sim.kill("SIGINT");
}
writeFileSync(join(out, "capture-log.txt"), log.join("\n") + "\n");
console.log(log.join("\n"));
