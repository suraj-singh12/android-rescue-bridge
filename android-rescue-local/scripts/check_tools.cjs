const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { execFileSync } = require("node:child_process");
const { fixture, until } = require("./browser_fixture.cjs");

async function checkTools(browser, output) {
  const device = await fixture(".", { largeCatalog: false });
  const page = await browser.newPage();
  page.setDefaultTimeout(8000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  const dialog = page.locator("#dialog");
  const click = name => page.getByRole("button", { name, exact: true }).click();
  const tool = async id => {
    await click("Tools");
    await click("Advanced acquisition");
    await page.locator('[data-key="tool-' + id + '"]').click();
    await page.locator('[data-kind="advanced-flow"]').waitFor();
  };
  const close = async () => {
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "hidden" });
  };
  const capture = async name => {
    assert(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth &&
      el.getBoundingClientRect().bottom <= innerHeight && el.contains(document.activeElement)));
    await page.screenshot({ path: path.join(output, name + ".png") });
  };
  const evidence = {};
  async function start(action, expected = "completed") {
    await dialog.locator('button[type="submit"]').click();
    await page.locator('[data-kind="advanced-review"]').waitFor();
    const response = page.waitForResponse(r => r.url().endsWith("/api/advanced/start"));
    await dialog.locator('button[type="submit"]').click();
    const { id } = await (await response).json();
    assert(id);
    const op = await until(async () => (await device.request("/api/operations?id=" + id)).json.operations[0],
      row => row.state === expected || ["failed", "partial", "completed", "unavailable"].includes(row.state), action);
    assert.equal(op.state, expected, JSON.stringify(op));
    await dialog.getByText(({ completed: "Completed", partial: "Partially completed", running: "Active",
      failed: "Failed" })[expected], { exact: true }).first().waitFor();
    evidence[action] = { state: op.state, items: op.result.items };
    return op;
  }
  try {
    fs.mkdirSync(output, { recursive: true });
    device.set({ packages: { "org.test.notes": ["base.apk", "split.apk"], "org.test.system": ["base.apk"] } });
    const apps = path.join(device.phone, "system/data/app/org.test.notes");
    fs.mkdirSync(apps, { recursive: true });
    fs.writeFileSync(path.join(device.phone, "note.txt"), "synthetic note");
    execFileSync("python3", ["-c", `
import zipfile, pathlib, sys
for name in ("base.apk", "split.apk"):
    with zipfile.ZipFile(pathlib.Path(sys.argv[1]) / name, "w") as archive:
        archive.writestr("AndroidManifest.xml", name)
`, apps]);
    await page.goto(device.info.url + "/?token=" + device.info.token);
    await page.getByText("Quick Rescue", { exact: true }).first().waitFor();
    for (const [width, height] of [[1280, 800], [800, 800], [660, 600]]) {
      await page.setViewportSize({ width, height });
      if (width === 660) await click("Terminal");
      await click("Tools");
      assert((await dialog.boundingBox()).width <= 450);
      await capture("tools-" + width);
      await click("Advanced acquisition");
      assert((await dialog.boundingBox()).width <= 560);
      assert.equal(await dialog.locator(".dialog-header .panel-back").innerText(), "Tools");
      assert.equal(await dialog.locator("footer .panel-back").count(), 0);
      await capture("advanced-" + width);
      await dialog.locator(".panel-back").click();
      assert.equal(await page.evaluate(() => document.activeElement.dataset.act), "advanced");
      await close();
      assert.equal(await page.evaluate(() => document.activeElement.dataset.act), "tools");
    }
    await click("Terminal");
    const generation = (await device.state()).connection_generation;
    const inventory = (await device.request("/api/advanced/inventory", { generation, action: "apks" })).json;
    const scope = { generation, action: "apks", inventory: inventory.inventory, destination: device.info.mac };
    assert.equal((await device.request("/api/advanced/review", { ...scope, selected: ["unlisted"] })).code, 400);
    const token = (await device.request("/api/advanced/review", { ...scope, selected: ["org.test.notes"] })).json.review;
    assert.equal((await device.request("/api/advanced/start", { review: token, destination: "/" })).code, 400);
    await device.request("/api/disconnect", {});
    await device.request("/api/connect", { serial: "SIMULATOR-001" });
    assert.equal((await device.request("/api/advanced/start", { review: token })).code, 409);
    await page.waitForFunction(previous => generation() !== previous && ready(), generation);
    await tool("apks");
    await page.locator("#advanced-query").fill("notes");
    await page.locator("#advanced-filter").selectOption("third-party");
    await page.locator("#advanced-all").check();
    await capture("app-selection");
    await dialog.locator('button[type="submit"]').click();
    await click("Edit selection");
    assert.equal(await page.locator("#advanced-query").inputValue(), "notes");
    assert(await page.locator("#advanced-all").isChecked());
    const apk = await start("apks");
    assert.equal(apk.result.artifact_count, 2);
    for (const name of ["base.apk", "split.apk"]) {
      assert.deepEqual(fs.readFileSync(path.join(apk.destination, "apps/apks/org.test.notes", name)),
        fs.readFileSync(path.join(apps, name)));
    }
    await close();
    await tool("appdata");
    assert(await page.locator('[data-app="org.test.system"]').isDisabled());
    await page.locator('[data-app="org.test.notes"]').check();
    const data = await start("appdata");
    assert.equal(execFileSync("tar", ["-xOf", path.join(data.destination, data.result.items[0].artifacts[0]),
      "files/note.txt"], { encoding: "utf8" }), "synthetic note");
    await close();
    await page.setViewportSize({ width: 800, height: 800 });
    await tool("providers");
    for (const key of ["sms", "mms", "calendar_events", "call_log"]) await dialog.locator('[value="' + key + '"]').check();
    const providers = await start("providers", "partial");
    assert.deepEqual(providers.result.items.map(row => row.status), ["exported", "empty", "unavailable", "restricted"]);
    assert.deepEqual(fs.readdirSync(path.join(providers.destination, "providers")).sort(), ["sms.txt", "status.json"]);
    assert.equal(fs.readFileSync(path.join(providers.destination, "providers/sms.txt"), "utf8"), "Row: 0 body=synthetic message\n");
    await capture("provider-results");
    await close();
    await tool("metadata");
    await capture("device-information");
    const report = await start("metadata");
    const saved = path.join(report.destination, "metadata/device-information.txt");
    assert.match(fs.readFileSync(saved, "utf8"), /Model: Rescue Simulator/);
    await close();
    await tool("bugreport");
    const bug = await start("bugreport");
    assert.equal(execFileSync("unzip", ["-p", path.join(bug.destination, "bugreport/report.zip"), "bugreport-test.txt"],
      { encoding: "utf8" }), "synthetic diagnostics");
    await close();
    await tool("auto");
    await dialog.locator('[value="metadata"]').check();
    await dialog.locator('[value="hash"]').check();
    await capture("scope");
    const combined = await start("auto");
    assert.deepEqual(combined.result.items.map(row => row.category), ["metadata", "hash"]);
    const manifest = path.join(combined.destination, "manifests/files.csv");
    const original = fs.readFileSync(manifest);
    assert.match(original.toString(), /device-information.txt/);
    for (const dir of ["storage", "providers", "apps", "bugreport"]) assert(!fs.existsSync(path.join(combined.destination, dir)));
    await close();
    device.set({ missing_report: true });
    await tool("bugreport");
    const failed = await start("missing-report", "failed");
    assert.equal(failed.result.artifact_count, 0);
    device.set({ missing_report: false });
    await click("Activity");
    const retry = dialog.locator(".tools-entry").filter({ hasText: "Android bug report" }).filter({ hasText: "Failed" });
    await retry.getByRole("button", { name: "Retry" }).click();
    await click("Collect bug report");
    await dialog.getByText("Completed", { exact: true }).waitFor();
    await close();
    const helper = path.resolve(device.phone, "../../bin/scrcpy");
    fs.writeFileSync(helper, '#!/bin/sh\ntest "$2" = SIMULATOR-001 || exit 1\necho "INFO: Texture: 720x1280"\nsleep 60\n', { mode: 0o755 });
    await tool("scrcpy");
    const screen = await start("scrcpy", "running");
    await click("Stop");
    await dialog.getByText("Cancelled", { exact: true }).waitFor();
    assert.equal((await device.request("/api/operations?id=" + screen.id)).json.operations[0].state, "cancelled");
    await close();
    await click("Tools");
    await click("Settings");
    await dialog.locator('[name="max_workers"]').fill("4");
    await click("Save settings");
    await dialog.waitFor({ state: "hidden" });
    assert.equal((await device.state()).settings.max_workers, 4);
    const settings = path.resolve(device.phone, "../../home/Library/Application Support/AndroidRescue/settings.json");
    assert.equal(JSON.parse(fs.readFileSync(settings)).max_workers, 4);
    assert.equal((await device.request("/api/settings", { max_workers: 0 })).code, 400);
    assert.equal(JSON.parse(fs.readFileSync(settings)).max_workers, 4);
    await click("Tools");
    await click("Connection help");
    await click("Check connection");
    await page.locator("#connection-help-state").filter({ hasText: "verified" }).waitFor();
    await click("Diagnostics");
    const download = page.waitForEvent("download");
    await click("Export redacted diagnostics");
    assert(!fs.readFileSync(await (await download).path(), "utf8").includes("SIMULATOR-001"));
    await close();
    await device.request("/api/disconnect", {});
    fs.appendFileSync(saved, "modified");
    await click("Tools");
    await click("Rescue History");
    await page.locator("#history-case").selectOption(report.destination);
    await click("advanced results");
    await dialog.locator("pre").filter({ hasText: "device-information.txt" }).waitFor();
    await click("Rescue History");
    await click("Verify saved files");
    await dialog.locator('select[name="case"]').waitFor();
    const hash = await start("hash", "failed");
    assert.equal(hash.result.items[0].status, "changed");
    await capture("verification");
    await close();
    await tool("hash");
    await dialog.locator('select[name="case"]').selectOption(combined.destination);
    await start("manifest");
    assert.deepEqual(fs.readFileSync(manifest), original);
    await click("Activity");
    await dialog.locator(".tools-entry").first().waitFor();
    await capture("activity");
    assert.deepEqual(errors, []);
    fs.writeFileSync(path.join(output, "advanced-results.json"), JSON.stringify(evidence, null, 2));
  } catch (error) {
    console.error(errors, (await dialog.textContent()).slice(0, 500));
    throw error;
  } finally {
    await page.close();
    await device.close();
  }
}
module.exports = checkTools;
