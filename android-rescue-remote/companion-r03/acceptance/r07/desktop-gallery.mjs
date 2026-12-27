// Capture the R0.7 desktop app against simulated phones (host only).
// usage: node desktop-gallery.mjs ARR_R07_SIM_BINARY OUT_DIR [PLAYWRIGHT_MODULE]
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createRequire } from "node:module";

const [bin, out, pwPath] = process.argv.slice(2);
const require = createRequire(import.meta.url);
const { chromium } = require(pwPath || "playwright");
mkdirSync(out, { recursive: true });
const work = mkdtempSync(join(tmpdir(), "arr-r07-gallery-"));
const sim = spawn(bin, ["--work", work, "--interval", "4s"], { stdio: ["ignore", "pipe", "inherit"] });
const url = await new Promise((ok) => sim.stdout.on("data", (d) => ok(String(d).trim().split("\n")[0])));
const log = [];
const shot = async (page, name) => { await page.screenshot({ path: join(out, name + ".png"), fullPage: true }); log.push(name); };
const waitText = (page, text, t = 60000) => page.waitForFunction((s) => document.body.innerText.includes(s), text, { timeout: t });

const browser = await chromium.launch();
try {
  for (const scheme of ["light", "dark"]) {
    const ctx = await browser.newContext({ viewport: { width: 1100, height: 900 }, colorScheme: scheme, deviceScaleFactor: 1 });
    const page = await ctx.newPage();
    await page.goto(url);
    await waitText(page, "Online");
    const s = scheme === "dark" ? "-dark" : "";
    await shot(page, `d01-my-devices${s}`);
    if (scheme === "light") {
      await page.selectOption(".device >> nth=0 >> select", "photos").catch(() => {});
      const pixel = page.locator(".device", { hasText: "Pixel test phone" });
      await pixel.locator("select").selectOption("photos");
      await pixel.locator(".quick").click();
      await waitText(page, "Waiting for the phone", 10000).catch(() => {});
      await shot(page, "d02-request-waiting");
      await waitText(page, "Complete");
      await shot(page, "d03-quick-rescue-complete");
      await pixel.locator(".browse").click();
      await waitText(page, "Recover selected");
      await page.locator(".tree input").nth(0).check();
      await page.locator(".tree input").nth(2).check();
      await shot(page, "d04-browse-choose");
      await page.locator("text=Recover selected").click();
      await page.waitForFunction(() => document.querySelectorAll(".job .pill").length >= 2 &&
        [...document.querySelectorAll(".job .pill")][0].textContent === "Complete", null, { timeout: 60000 });
      await shot(page, "d05-browse-complete");
      await pixel.locator("summary").click();
      await shot(page, "d06-keep-a-copy");
      await page.locator("#pair-open").click();
      await page.fill("#invite", readFileSync(join(work, "invite.txt"), "utf8"));
      await page.fill("#pname", "Galaxy test phone");
      await page.locator("#pair-go").click();
      await waitText(page, "Compare this code");
      await shot(page, "d07-pair-compare");
      await waitText(page, "is paired", 20000);
      await shot(page, "d08-paired");
      await page.fill("#code", "NOT-A-CODE");
      await page.locator("#code-go").click();
      await waitText(page, "Could not send the stop");
      await shot(page, "d09-stop-code-error");
      await page.setViewportSize({ width: 390, height: 844 });
      await shot(page, "d10-narrow");
    }
    await ctx.close();
  }
  // Accessibility smoke: every button has a name, inputs have labels.
  const ctx = await browser.newContext();
  const page = await ctx.newPage();
  await page.goto(url);
  await waitText(page, "My Devices");
  const unnamed = await page.$$eval("button, select, input, textarea", (els) =>
    els.filter((e) => e.offsetParent !== null && !(e.textContent.trim() || e.getAttribute("aria-label") || (e.labels && e.labels.length) || e.placeholder)).length);
  const base = url.split("?")[0].replace(/\/$/, "");
  const noToken = (await fetch(base + "/api/state")).status;
  const badToken = (await fetch(base + "/?t=wrong")).status;
  const crossOrigin = (await fetch(base + "/api/jobs", { method: "POST", headers: { Origin: "https://evil.example" }, body: "{}" })).status;
  log.push(`bad_token_status=${badToken}`, `cross_origin_post_without_cookie_status=${crossOrigin}`);
  log.push(`a11y_unnamed_controls=${unnamed}`, `api_without_token_status=${noToken}`);
  await ctx.close();
} finally {
  await browser.close();
  sim.kill("SIGINT");
}
writeFileSync(join(out, "capture-log.txt"), log.join("\n") + "\n");
console.log(log.join("\n"));
