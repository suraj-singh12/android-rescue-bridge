// Capture the R0.12 desktop app's synchronisation screens against a
// simulated phone running Companion's engine code with a real Syncthing
// (host only): set up by itself and up to date, receiving through a
// private loopback relay with progress, speed and time left, advanced
// details, a recovery waiting for an unreachable phone with the
// synchronised folders offered, and a narrow dark view.
// The R0.11 screens are captured by acceptance/r011/desktop-gallery.mjs.
// usage: node desktop-gallery.mjs ARR_R07_SIM OUT_DIR WORK SYNCTHING STRELAYSRV [PLAYWRIGHT_MODULE]
import { spawn } from "node:child_process";
import { mkdirSync, writeFileSync, rmSync, openSync, writeSync, closeSync } from "node:fs";
import { join } from "node:path";
import { createRequire } from "node:module";
import { randomBytes } from "node:crypto";
import { createServer } from "node:net";

const [bin, out, work, st, relaysrv, pwPath] = process.argv.slice(2);
const require = createRequire(import.meta.url);
const { chromium } = require(pwPath || "playwright");
mkdirSync(out, { recursive: true });
rmSync(work, { recursive: true, force: true });
const log = [];
const shot = async (page, name, full = true) => { await page.screenshot({ path: join(out, name + ".png"), fullPage: full }); log.push(name); };
const waitText = (page, text, t = 120000) => page.waitForFunction((s) => document.body.innerText.includes(s), text, { timeout: t });
const settle = (ms = 700) => new Promise((r) => setTimeout(r, ms));
const procs = [];
const freePort = () => new Promise((ok) => { const s = createServer(); s.listen(0, "127.0.0.1", () => { const p = s.address().port; s.close(() => ok(p)); }); });
function startSim(dir, extra = []) {
  const s = spawn(bin, ["--work", dir, "--interval", "2s", "--second-offline=false", ...extra], { stdio: ["ignore", "pipe", "ignore"] });
  procs.push(s);
  return new Promise((ok) => s.stdout.on("data", (d) => ok(String(d).trim().split("\n")[0])));
}
function startRelay(rate) {
  mkdirSync(join(work, "relay-keys"), { recursive: true });
  return freePort().then((port) => new Promise((ok) => {
    const r = spawn(relaysrv, ["-pools=", "-listen", `127.0.0.1:${port}`, "-keys", join(work, "relay-keys"), "-status-srv", "", "-per-session-rate", String(rate)],
      { stdio: ["ignore", "pipe", "pipe"] });
    procs.push(r);
    const seen = (d) => { const m = String(d).match(/URI: (relay:\/\/\S+)/); if (m) ok(m[1]); };
    r.stdout.on("data", seen); r.stderr.on("data", seen);
  }));
}
function bigFile(path, mib) {
  mkdirSync(join(path, ".."), { recursive: true });
  const fd = openSync(path, "w");
  for (let i = 0; i < mib; i++) writeSync(fd, randomBytes(1 << 20));
  closeSync(fd);
}

const browser = await chromium.launch();
try {
  // 1. Direct loopback: set up from the phone's offer, then up to date.
  const [pa, pb] = [await freePort(), await freePort()];
  const url = await startSim(join(work, "direct"), ["--sync-engine", st, "--sync-listen", `tcp://127.0.0.1:${pa}`, "--sync-mac-listen", `tcp://127.0.0.1:${pb}`,
    "--dead-file", join(work, "DEAD")]);
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: "light" });
  const page = await ctx.newPage();
  await page.goto(url);
  await waitText(page, "Up to date with the phone");
  await settle(1000);
  await page.locator(".device", { hasText: "Pixel test phone" }).locator(".sync").scrollIntoViewIfNeeded();
  await shot(page, "s01-synchronised-up-to-date");
  await page.locator(".device", { hasText: "Pixel test phone" }).locator(".sync-adv summary").click();
  await settle();
  await shot(page, "s02-advanced-details", false);
  // 2. The phone becomes unreachable; a recovery waits and offers the synchronised copies.
  writeFileSync(join(work, "DEAD"), "");
  await page.waitForFunction(() => !document.body.innerText.includes("Up to date with the phone"), null, { timeout: 120000 });
  await page.evaluate(() => api("/api/jobs", { device: state.devices.find((d) => d.name.startsWith("Pixel")).id, kind: "recover", filter: "photos" }).then(refresh));
  await waitText(page, "If a direct connection is not possible");
  await settle(800);
  await page.locator(".job").first().scrollIntoViewIfNeeded();
  await shot(page, "s03-recovery-waiting-offers-synchronised-copies", false);
  // Narrow and dark.
  const c2 = await browser.newContext({ viewport: { width: 390, height: 844 }, colorScheme: "dark" });
  const p2 = await c2.newPage();
  await p2.goto(url);
  await waitText(p2, "Synchronised files");
  await settle(800);
  await p2.locator(".sync").first().scrollIntoViewIfNeeded();
  await shot(p2, "s05-narrow-dark", false);
  log.push(`a11y_unnamed_controls=${await page.$$eval("button, select, input, textarea, img, progress", (els) =>
    els.filter((e) => e.offsetParent !== null && !(e.textContent.trim() || e.getAttribute("aria-label") || e.getAttribute("alt") || (e.labels && e.labels.length) || e.placeholder)).length)}`);
  log.push(`manual_link_controls=${await page.$$eval("input.sync-id, .sync-qr, .sync-link", (els) => els.length)}`);
  await c2.close();
  await ctx.close();

  // 3. Through a private relay limited to 3 MiB/s: receiving, with speed and time left.
  const relay = await startRelay(3 << 20);
  bigFile(join(work, "relay", "phone", "DCIM", "Camera", "VID_big.mp4"), 160);
  const url2 = await startSim(join(work, "relay"), ["--sync-engine", st, "--sync-listen", relay, "--sync-mac-listen", relay]);
  const c3 = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: "light" });
  const p3 = await c3.newPage();
  await p3.goto(url2);
  await waitText(p3, "Receiving through a relay");
  await p3.waitForFunction(() => /\/s ·/.test(document.querySelector(".sync-status")?.textContent || ""), null, { timeout: 120000 });
  await settle(2500);
  await p3.locator(".device", { hasText: "Pixel test phone" }).locator(".sync").scrollIntoViewIfNeeded();
  await shot(p3, "s04-receiving-through-relay", false);
  log.push(`relay_status=${await p3.locator(".sync-status").first().textContent()}`);
  await c3.close();
} finally {
  await browser.close();
  for (const s of procs) s.kill("SIGINT");
}
writeFileSync(join(out, "capture-log.txt"), log.join("\n") + "\n");
console.log(log.join("\n"));
