// Capture the R0.9 desktop app against simulated phones (host only):
// saved copies, a dead phone, accidental deletion, an off-Mac copy and
// the optional Syncthing panel with a real Syncthing playing the phone.
// usage: node desktop-gallery.mjs ARR_R07_SIM RESTIC SYNCTHING OUT_DIR [PLAYWRIGHT_MODULE]
import { spawn, execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, writeFileSync, readFileSync, rmSync, writeFileSync as touch, readdirSync, unlinkSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createRequire } from "node:module";
import { randomBytes } from "node:crypto";

const [bin, restic, syncthing, out, pwPath] = process.argv.slice(2);
const require = createRequire(import.meta.url);
const { chromium } = require(pwPath || "playwright");
mkdirSync(out, { recursive: true });
const work = mkdtempSync(join(tmpdir(), "arr-r09-gallery-"));
const dead = join(work, "DEAD");
const args = ["--work", work, "--interval", "3s", "--restic", restic, "--dead-file", dead];
if (syncthing) args.push("--syncthing", syncthing);
const sim = spawn(bin, args, { stdio: ["ignore", "pipe", "inherit"] });
const url = await new Promise((ok) => sim.stdout.on("data", (d) => ok(String(d).trim().split("\n")[0])));
const log = [];
const shot = async (page, name) => { await page.screenshot({ path: join(out, name + ".png"), fullPage: true }); log.push(name); };
const waitText = (page, text, t = 90000) => page.waitForFunction((s) => document.body.innerText.includes(s), text, { timeout: t });
const api = (page, path, body) => page.evaluate(async ([p, b]) => {
  const r = await fetch(p, b === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(b) });
  return r.json();
}, [path, body]);

// A real Syncthing instance plays the phone's Syncthing-Fork (loopback only).
let phoneST = null;
async function startPhoneSyncthing() {
  const home = join(work, "phone-syncthing");
  execFileSync(syncthing, ["generate", "--home", home, "--no-port-probing"], { env: { ...process.env, STNODEFAULTFOLDER: "1" }, stdio: "ignore" });
  let cfg = readFileSync(join(home, "config.xml"), "utf8");
  for (const [k, v] of [["globalAnnounceEnabled", "false"], ["localAnnounceEnabled", "false"], ["relaysEnabled", "false"], ["natEnabled", "false"], ["urAccepted", "-1"], ["crashReportingEnabled", "false"]])
    cfg = cfg.replace(new RegExp(`<${k}>[^<]*</${k}>`, "g"), `<${k}>${v}</${k}>`);
  cfg = cfg.replace(/(\s*<listenAddress>[^<]*<\/listenAddress>)+/, "\n        <listenAddress>tcp://127.0.0.1:22011</listenAddress>");
  writeFileSync(join(home, "config.xml"), cfg);
  const key = randomBytes(16).toString("hex");
  const p = spawn(syncthing, ["serve", "--home", home, "--no-browser", "--no-restart", "--no-upgrade", "--gui-address", "http://127.0.0.1:28411", "--gui-apikey", key], { stdio: "ignore" });
  const call = async (method, path, body) => {
    const r = await fetch("http://127.0.0.1:28411" + path, { method, headers: { "X-API-Key": key, "Content-Type": "application/json" }, body: body ? JSON.stringify(body) : undefined });
    const t = await r.text();
    return t ? JSON.parse(t) : {};
  };
  for (let i = 0; i < 100; i++) { try { await call("GET", "/rest/system/ping"); break; } catch { await new Promise((r) => setTimeout(r, 300)); } }
  const id = (await call("GET", "/rest/system/status")).myID;
  phoneST = { p, call, id };
  return phoneST;
}

const browser = await chromium.launch();
try {
  const ctx = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: "light", deviceScaleFactor: 1 });
  const page = await ctx.newPage();
  await page.goto(url);
  await waitText(page, "Online");
  const pixel = page.locator(".device", { hasText: "Pixel test phone" });
  await page.locator("#saved-h").scrollIntoViewIfNeeded();
  await shot(page, "r01-saved-copies-off");
  await page.locator("#saved-enable").click();
  await waitText(page, "Your recovery code");
  await shot(page, "r02-recovery-code-once");
  await page.locator("#code-done").click();
  const st0 = await api(page, "/api/state");
  const dev = st0.devices.find((d) => d.name === "Pixel test phone").id;
  await api(page, "/api/jobs", { device: dev, kind: "backup", filter: "all" });
  await waitText(page, "test recovery passed");
  await pixel.scrollIntoViewIfNeeded();
  await shot(page, "r03-saved-copy-verified");
  // The phone dies: unreachable and its files are gone.
  touch(dead, "");
  rmSync(join(work, "phone"), { recursive: true, force: true });
  await waitText(page, "Offline", 120000).catch(() => {});
  await pixel.locator(".quick").click();
  await waitText(page, "Recover from the saved copy instead", 30000);
  await shot(page, "r04-phone-unreachable-offer-saved");
  await page.locator("text=Recover from the saved copy instead").first().click();
  await waitText(page, "Show files");
  await shot(page, "r05-saved-versions");
  await page.locator("#versions button").first().click();
  await waitText(page, "Saved copy of");
  await page.locator("#files-all").check();
  await shot(page, "r06-saved-files-not-current");
  await page.locator("#files-go").click();
  await page.waitForFunction(() => [...document.querySelectorAll(".job")].some((j) => j.innerText.includes("From saved copy") && j.innerText.includes("Complete")), null, { timeout: 90000 });
  await page.locator("#jobs-h").scrollIntoViewIfNeeded();
  await shot(page, "r07-restore-complete-phone-dead");
  // The phone comes back with three files deleted by accident.
  unlinkSync(dead);
  // The simulator's phone files come back (copied from the Mac's mirror).
  const macRoot = join(work, "Android Rescue R07");
  const mirror = join(macRoot, readdirSync(macRoot).find((n) => n.startsWith("Pixel test phone")), "Backup");
  mkdirSync(join(work, "phone"), { recursive: true });
  for (const scope of ["DCIM", "Documents"]) execFileSync("cp", ["-R", join(mirror, scope), join(work, "phone") + "/"]);
  for (const f of ["DCIM/Burst/BURST_0001.jpg", "DCIM/Burst/BURST_0002.jpg", "Documents/notes.txt"]) rmSync(join(work, "phone", f), { force: true });
  await waitText(page, "Online", 120000);
  await new Promise((r) => setTimeout(r, 1500));
  await api(page, "/api/jobs", { device: dev, kind: "backup", filter: "all" });
  await page.waitForFunction(() => document.body.innerText.includes("Keep a copy") && [...document.querySelectorAll(".job")].filter((j) => j.innerText.includes("Keep a copy") && j.innerText.includes("Complete")).length >= 2, null, { timeout: 120000 });
  await waitText(page, "test recovery passed");
  await new Promise((r) => setTimeout(r, 4000));
  await pixel.locator(".from-saved").click();
  await waitText(page, "Show files");
  await page.locator("#versions button").nth(1).click();
  await waitText(page, "not on the phone at the newest copy");
  await page.selectOption("#files-filter", "gone");
  await shot(page, "r08-deleted-files-in-earlier-copy");
  await page.locator("#browse-close").click();
  // Off-Mac copy to a folder (stands in for a USB drive).
  await page.fill("#offmac", join(work, "usb-drive", "Android Rescue"));
  await page.locator("#offmac-go").click();
  await waitText(page, "recovery code has changed");
  await page.locator("#saved-h").scrollIntoViewIfNeeded();
  await shot(page, "r09-offmac-new-code");
  await page.locator("#code-done").click();
  await shot(page, "r10-saved-settings");
  if (syncthing) {
    const ph = await startPhoneSyncthing();
    await pixel.locator("summary").click();
    await pixel.locator(".sync-id").fill(ph.id);
    await pixel.locator(".sync-link").click();
    const macID = await page.waitForFunction(() => fetch("/api/state").then((r) => r.json()).then((s) => s.sync.mac_id || null), null, { timeout: 60000 }).then((h) => h.jsonValue());
    const share = join(work, "phone-camera");
    mkdirSync(share, { recursive: true });
    for (let i = 1; i <= 25; i++) writeFileSync(join(share, `IMG_${String(i).padStart(4, "0")}.jpg`), randomBytes(40000 + i * 1000));
    await ph.call("PUT", `/rest/config/devices/${macID}`, { deviceID: macID, name: "Mac", addresses: ["tcp://127.0.0.1:22000"] });
    await ph.call("PUT", "/rest/config/folders/cam-gallery", { id: "cam-gallery", label: "Camera", path: share, type: "sendonly", devices: [{ deviceID: macID }], rescanIntervalS: 5 });
    await waitText(page, "The phone offers", 90000);
    await pixel.locator(".sync").scrollIntoViewIfNeeded();
    await shot(page, "r11-syncthing-offer");
    await pixel.locator("text=Keep copies of this folder").click();
    await waitText(page, "up to date, 25 files", 120000);
    await pixel.locator(".sync").scrollIntoViewIfNeeded();
    await shot(page, "r12-syncthing-up-to-date");
  }
  for (const scheme of ["dark"]) {
    const c2 = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: scheme });
    const p2 = await c2.newPage();
    await p2.goto(url);
    await waitText(p2, "Last saved copy");
    await shot(p2, "r13-my-devices-saved-dark");
    await p2.setViewportSize({ width: 390, height: 844 });
    await shot(p2, "r14-narrow-dark");
    await c2.close();
  }
  const unnamed = await page.$$eval("button, select, input, textarea, img", (els) =>
    els.filter((e) => e.offsetParent !== null && !(e.textContent.trim() || e.getAttribute("aria-label") || e.getAttribute("alt") || (e.labels && e.labels.length) || e.placeholder)).length);
  const base = url.split("?")[0].replace(/\/$/, "");
  log.push(`a11y_unnamed_controls=${unnamed}`);
  log.push(`api_saved_without_token_status=${(await fetch(base + "/api/saved/enable", { method: "POST", body: "{}" })).status}`);
  log.push(`restore_cross_origin_status=${(await fetch(base + "/api/devices/x/restore", { method: "POST", headers: { Origin: "https://evil.example" }, body: "{}" })).status}`);
  const body = await page.content();
  log.push(`recovery_code_left_in_page=${/[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}/.test(body)}`);
  await ctx.close();
} finally {
  await browser.close();
  sim.kill("SIGINT");
  if (phoneST) phoneST.p.kill("SIGINT");
}
writeFileSync(join(out, "capture-log.txt"), log.join("\n") + "\n");
console.log(log.join("\n"));
