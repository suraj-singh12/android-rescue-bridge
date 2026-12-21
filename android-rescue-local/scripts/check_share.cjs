// The Share workspace beyond the main journey: connection states, destination browsing, conflicts,
// large folders, navigation and reload during a send, cancellation and double-submit protection.
// Real routes and worker against the synthetic ADB fixture.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { fixture, until, wait } = require("./browser_fixture.cjs");
const sharePage = require("./share_page.cjs");

const SIZES = [[1440, 900], [1280, 800], [800, 800], [660, 600]];

module.exports = async (browser, output) => {
  const f = await fixture(".", { largeCatalog: false });
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  page.setDefaultTimeout(9000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  const dialog = page.locator("#dialog"), share = sharePage(page), content = share.content;
  const click = name => page.getByRole("button", { name, exact: true }).click();
  const local = name => path.join(f.info.mac, name);
  const remote = name => path.join(f.phone, "sdcard", name);
  const operations = async () => (await f.request("/api/operations")).json.operations.filter(op => op.kind === "send");
  const get = async id => (await f.request("/api/operations?id=" + id)).json.operations[0];
  const ended = ["completed", "partial", "failed", "cancelled", "interrupted"];
  const finished = async (id, expected) => {
    const op = await until(() => get(id), row => ended.includes(row.state), id, 40000);
    assert.equal(op.state, expected, JSON.stringify(op));
    return op;
  };
  const shots = async name => {
    for (const [width, height] of SIZES) {
      await page.setViewportSize({ width, height });
      await wait(120);
      if (await content.locator(".share-page").count() && !await dialog.isVisible()) await share.check(name + " " + width);
      await page.screenshot({ path: path.join(output, name + "-" + width + ".png") });
      if (!await dialog.isVisible()) await share.listShot(path.join(output, name + "-list-" + width + ".png"));
    }
    await page.setViewportSize({ width: 1280, height: 800 });
  };
  try {
    fs.mkdirSync(output, { recursive: true });
    fs.mkdirSync(local("Holiday/Day 1"), { recursive: true });
    fs.mkdirSync(local("Holiday/Empty"));
    fs.writeFileSync(local("Holiday/Day 1/Café terrace.jpg"), "terrace");
    fs.writeFileSync(local("Holiday/.hidden"), "hidden");
    fs.writeFileSync(local("Budget 2026.txt"), "budget");
    fs.writeFileSync(local("taken.txt"), "from the Mac");
    fs.symlinkSync(local("Budget 2026.txt"), local("alias"));
    fs.mkdirSync(local("Many"));
    for (let i = 0; i < 1500; i++) fs.writeFileSync(local(`Many/item ${String(i).padStart(4, "0")}.txt`), "x");
    fs.mkdirSync(local("Slow"));
    for (const name of ["a.bin", "b.bin", "c.bin", "d.bin"]) fs.writeFileSync(local("Slow/" + name), name.repeat(2000));

    // 1. Share sits beside Files and is useful before a phone is ready.
    f.set({ visible: false });
    await until(f.state, state => state.state !== "connected", "phone leaves");
    await page.goto(f.info.url + "/?token=" + f.info.token);
    assert.deepEqual((await page.locator(".sidebar-nav [data-key^='nav-'], nav [data-key^='nav-']").allInnerTexts()).map(text => text.trim()).slice(0, 4),
      ["Rescue", "Files", "Share", "Transfers"]);
    await share.open();
    await content.locator(".share-connect").waitFor();
    assert(await content.locator('[data-key="share-browse"]').isDisabled());
    await share.add([local("Holiday"), local("Budget 2026.txt")]);
    await content.getByText("Your selection is kept.").waitFor();
    assert(await content.locator('[data-key="share-review"]').isDisabled());
    await content.getByText("Connect your phone to review and send.").waitFor();
    assert.equal(await content.locator("[draggable=true], .dropzone, [data-drop]").count(), 0, "no drag-and-drop affordance is shown");
    await shots("share-no-phone");
    f.set({ visible: true, authorized: false });
    await content.getByText("Approve the connection on your phone").waitFor({ timeout: 20000 });
    await shots("share-authorization");
    f.set({ visible: true, authorized: true });
    await until(f.state, state => state.state === "connected", "phone returns");
    await content.locator('[data-key="share-review"]:enabled').waitFor({ timeout: 20000 });
    assert.equal(await share.rows.count(), 2, "the selection survives the connection change");

    // 2. Finder-style list: counts and sizes, folder contents on demand, unsupported items called out.
    await content.getByRole("button", { name: "Show contents of Holiday" }).click();
    await content.locator(".share-children").getByText("Day 1").waitFor();
    await content.locator(".share-children").getByText(".hidden").waitFor();
    await share.add([local("alias"), local("missing.txt")]);
    await content.getByText("No longer on this Mac").waitFor();
    assert(await content.locator('[data-key="share-review"]').isDisabled());
    await shots("share-selection-issues");
    await content.getByRole("button", { name: "Remove alias" }).click();
    await content.getByRole("button", { name: "Remove missing.txt" }).click();
    await content.locator('[data-key="share-review"]:enabled').waitFor();

    // The picker buttons add what the Mac chooser returns. The chooser itself is native and is stubbed here.
    if (await content.locator('[data-key="share-add-files"]').count()) {
      await page.route("**/api/outbound/choose", route => route.fulfill({ json: { paths: [local("taken.txt"), local("Budget 2026.txt")] } }));
      await click("Add files");
      await content.locator(".share-source .share-row").nth(2).waitFor();
      assert.equal(await share.rows.count(), 3, "a file picked twice is listed once");
      await content.getByRole("button", { name: "Remove taken.txt" }).click();
      await page.unroute("**/api/outbound/choose");
    }

    // 3. Destination browsing keeps the selection, stays inside shared storage and can be cancelled.
    await click("Change");
    await content.locator(".share-browser").waitFor();
    await content.getByRole("button", { name: "Phone storage", exact: true }).click();
    await content.locator(".share-folder").first().waitFor();
    const folders = await content.locator(".share-folder").allInnerTexts();
    assert(folders.some(name => name.trim() === "DCIM") && !folders.some(name => name.trim() === "Android"), JSON.stringify(folders));
    await shots("share-destination");
    await click("Cancel");
    await content.getByText("Phone storage › Download").waitFor();
    assert.equal(await share.rows.count(), 2);
    await share.destination(["DCIM", "Camera"]);
    await content.getByText("Phone storage › DCIM › Camera").waitFor();
    assert.equal(await share.rows.count(), 2);
    for (const bad of ["/data/local/tmp", "/sdcard/Android/data", "/sdcard/../data"]) {
      const refused = await f.request("/api/outbound/review", { action: "send", generation: (await f.state()).connection_generation, paths: [local("Budget 2026.txt")], phone: bad });
      assert.equal(refused.code, 400, bad);
    }
    await share.destination(["Download"]);

    // 4. A name already on the phone is announced at review and never replaced.
    fs.writeFileSync(remote("Download/taken.txt"), "already on the phone");
    await share.add([local("taken.txt")]);
    await share.review();
    await content.getByText("Already on phone").waitFor();
    await content.getByText(/already (exists|on the phone|in use)/i).first().waitFor();
    await shots("share-review-conflict");
    const mixed = await finished(await share.send(), "partial");
    assert.equal(fs.readFileSync(remote("Download/taken.txt"), "utf8"), "already on the phone");
    assert.equal(fs.readFileSync(remote("Download/Holiday/Day 1/Café terrace.jpg"), "utf8"), "terrace");
    assert.equal(fs.readFileSync(remote("Download/Holiday/.hidden"), "utf8"), "hidden");
    assert(fs.statSync(remote("Download/Holiday/Empty")).isDirectory());
    assert.equal(mixed.result.items.filter(row => row.status === "conflict").length, 1);
    await share.title("Sent with issues");
    await content.getByText("Name in use").first().waitFor();
    await shots("share-partial");

    // 5. Open phone folder lands in Files at the destination. Share more starts clean.
    await click("Open phone folder");
    await page.locator('[data-key="nav-browse"][aria-current="page"]').waitFor();
    await content.getByText("taken.txt").first().waitFor();
    await share.open();
    await share.title("Sent with issues");
    await click("Share more");
    await page.getByRole("heading", { name: "Share with your phone" }).waitFor();
    assert.equal(await share.rows.count(), 0);

    // 6. A large folder is summarised, not rendered row by row.
    await share.add([local("Many")]);
    await content.getByText("1,500 files").first().waitFor();
    await content.getByRole("button", { name: "Show contents of Many" }).click();
    await content.getByText("more at this level").waitFor();
    assert((await content.locator(".share-children li").count()) <= 200, "folder contents are capped");
    await share.review();
    assert((await content.locator(".share-page *").count()) < 1200, "the review does not render every file");
    await shots("share-large-review");
    await click("Back");
    await click("Clear all");
    assert.equal(await share.rows.count(), 0);

    // 7. One send per review, and it survives navigation, Terminal and a reload.
    await share.add([local("Slow")]);
    await share.review();
    f.set({ push_delay: 1.2 });
    const before = (await operations()).length;
    let starts = 0;
    page.on("request", request => { if (request.url().endsWith("/api/advanced/start")) starts++; });
    const response = page.waitForResponse(r => r.url().endsWith("/api/advanced/start"));
    await content.locator('[data-key="share-send"]').dblclick();
    const { id } = await (await response).json();
    await content.locator(".share-job progress").waitFor();
    assert.equal(starts, 1, "a double click starts one send");
    const replay = await f.request("/api/advanced/start", { review: "not-a-review" });
    assert.notEqual(replay.code, 200);
    await content.getByRole("heading", { name: /^Sending to / }).waitFor();
    await content.getByText(/of 4 files sent/).waitFor();
    await content.getByText(/^(Sending|Checking) Slow\//).waitFor();
    await shots("share-sending");
    await click("Files");
    await page.locator("#active-copy .active-strip").getByText(/Sending to phone/).waitFor();
    await shots("share-banner-on-files");
    await click("Transfers");
    await page.locator('[aria-label="Sent to your phone"] .history-row').first().waitFor();
    await click("Terminal");
    await page.locator("#workbench.dock-open").waitFor();
    await share.open();
    await content.getByText(/of 4 files sent/).waitFor();
    await shots("share-sending-terminal");
    await click("Terminal");
    await page.reload();
    await content.locator(".share-job").waitFor();
    assert.equal(await page.locator('[data-key="nav-share"]').getAttribute("aria-current"), "page", "a reload returns to the running send");
    assert.equal((await operations()).length, before + 1, "navigation and reload never start another send");
    f.set({ push_delay: 0 });
    const slow = await finished(id, "completed");
    assert.equal(slow.result.items.length, 4);
    await share.title("Sent to your phone");
    for (const name of ["a.bin", "b.bin", "c.bin", "d.bin"]) assert.deepEqual(fs.readFileSync(remote("Download/Slow/" + name)), fs.readFileSync(local("Slow/" + name)));
    assert.equal((await operations()).length, before + 1);

    // 8. Cancelling stops before the next item and says what was confirmed.
    fs.renameSync(local("Slow"), local("Slow again"));
    await click("Share more");
    await share.add([local("Slow again")]);
    await share.review();
    f.set({ push_delay: 1.2 });
    const cancelId = await share.send();
    await until(() => get(cancelId), op => (op.result?.items || []).some(row => row.status === "completed"), "first item confirmed", 30000);
    await click("Cancel send");
    f.set({ push_delay: 0 });
    const cancelled = await finished(cancelId, "cancelled");
    const kept = cancelled.result.items.filter(row => row.status === "completed").length;
    assert(kept >= 1 && kept < 4, JSON.stringify(cancelled.result.items.map(row => row.status)));
    assert.equal(fs.readdirSync(remote("Download/Slow again")).filter(name => !name.startsWith(".rescue-")).length, kept);
    await content.locator(".share-job.attention-job").waitFor();
    await shots("share-cancelled");

    // 9. Long names keep the width of the row at every size, with and without Terminal docked.
    const report = "Отчёт о поездке — 夏の旅行の写真と領収書 – résumé final (version 2).pdf", archive = "Семейный архив — 家族のアーカイブ 2026";
    fs.mkdirSync(local(archive + "/Письма и документы за январь и февраль"), { recursive: true });
    fs.writeFileSync(local(archive + "/Письма и документы за январь и февраль/письмо.txt"), "letter");
    fs.writeFileSync(local(archive + "/" + report), "nested report");
    fs.writeFileSync(local(report), "report");
    fs.writeFileSync(remote("Download/" + report), "already on the phone");
    await click("Share more");
    await share.add([local(archive), local(report), local("Budget 2026.txt")]);
    await content.getByRole("button", { name: "Show contents of " + archive }).click();
    await content.locator(".share-children li").nth(1).waitFor();
    await shots("share-long-names");
    await share.review();
    await content.getByText("Already on the phone · will be skipped").first().waitFor();
    await content.locator(".share-reviewed summary").click();
    await shots("share-long-names-review");
    for (const docked of [false, true]) {
      if (docked) await click("Terminal");
      if (docked) await page.locator("#workbench.dock-open").waitFor();
      for (const [width, height] of SIZES.slice(2)) {
        await page.setViewportSize({ width, height });
        await wait(120);
        const send = content.locator('[data-key="share-send"]'), label = (docked ? "-terminal-" : "-") + width + ".png";
        await content.locator(".share-reviewed .share-row").first().scrollIntoViewIfNeeded();
        await page.screenshot({ path: path.join(output, "share-long-names-review-rows" + label) });
        await send.scrollIntoViewIfNeeded();
        await send.click({ trial: true });
        const box = await send.boundingBox(), dock = docked ? await page.locator("#terminal").boundingBox() : { y: height };
        assert(box.y + box.height <= dock.y + 1, "Send stays visible at " + width + (docked ? " with Terminal docked" : ""));
        await share.check("long names " + width + (docked ? " with Terminal" : ""));
        await page.screenshot({ path: path.join(output, "share-long-names-review-send" + label) });
      }
    }
    await page.setViewportSize({ width: 1280, height: 800 });
    await click("Terminal");
    await click("Back");
    await content.getByRole("button", { name: "Hide contents of " + archive }).waitFor();
    assert.equal(await share.rows.count(), 3, "Back keeps the selection");
    await click("Clear all");

    // 10. Copying from the phone and Install apps are untouched by Share.
    await click("Tools");
    await click("Install apps");
    await dialog.getByRole("heading", { name: "Install apps" }).waitFor();
    await page.keyboard.press("Escape");
    assert.deepEqual(errors, []);
  } finally {
    await page.close();
    await f.close();
  }
};
