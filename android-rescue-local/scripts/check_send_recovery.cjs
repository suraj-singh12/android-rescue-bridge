// Folder sends, verified connection loss, same-phone retry, the result banner and Terminal tab
// close controls, driven through the real routes and worker against the synthetic ADB fixture.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { fixture, until, wait } = require("./browser_fixture.cjs");
const sharePage = require("./share_page.cjs");

const SIZES = [[1280, 800], [800, 800], [660, 600]];

module.exports = async (browser, output) => {
  const f = await fixture(".", { largeCatalog: false });
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  page.setDefaultTimeout(9000);
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  const dialog = page.locator("#dialog"), share = sharePage(page), content = share.content;
  const click = name => page.getByRole("button", { name, exact: true }).click();
  const local = name => path.join(f.info.mac, name);
  const remote = name => path.join(f.phone, "sdcard/Download", name);
  const get = async id => (await f.request("/api/operations?id=" + id)).json.operations[0];
  const ended = ["completed", "partial", "failed", "cancelled", "interrupted"];
  const finished = async (id, expected) => {
    const op = await until(() => get(id), row => ended.includes(row.state), id);
    assert.equal(op.state, expected, JSON.stringify(op));
    return op;
  };
  const pushes = () => f.adbLog().filter(line => line.includes('"push"')).length;
  const walk = (dir, base = dir) => fs.readdirSync(dir, { withFileTypes: true }).flatMap(entry =>
    entry.isDirectory() ? [path.relative(base, path.join(dir, entry.name)) + "/", ...walk(path.join(dir, entry.name), base)] :
      [path.relative(base, path.join(dir, entry.name))]).sort();
  // The dialog keeps a margin, never scrolls sideways, and its last action clears the next divider.
  const geometry = () => dialog.evaluate(el => {
    const box = el.getBoundingClientRect(), actions = el.querySelector(".tools-actions"), next = el.querySelector(".tool-technical");
    const body = el.querySelector(".dialog-body");
    return { top: box.top, bottom: innerHeight - box.bottom, side: box.left, height: box.height / innerHeight,
      overflow: el.scrollWidth > el.clientWidth || body.scrollWidth > body.clientWidth,
      nested: [...body.querySelectorAll("*")].filter(node => node.scrollHeight > node.clientHeight + 1 &&
        /auto|scroll/.test(getComputedStyle(node).overflowY) && body.scrollHeight > body.clientHeight + 1).length,
      gap: actions && next ? next.getBoundingClientRect().top - actions.getBoundingClientRect().bottom : null };
  });
  const shots = async (name, check = true) => {
    for (const [width, height] of SIZES) {
      await page.setViewportSize({ width, height });
      await wait(120);
      if (check && await content.locator(".share-page").count() && !await dialog.isVisible()) await share.check(name + " " + width);
      if (check && await dialog.isVisible()) {
        const g = await geometry();
        assert(g.top >= 12 && g.bottom >= 12 && g.side >= 12 && !g.overflow, name + " " + width + " " + JSON.stringify(g));
        if (g.gap !== null) assert(g.gap >= 12 && g.gap <= 18, name + " action gap " + JSON.stringify(g));
        assert.equal(g.nested, 0, name + " nested scrolling " + width);
      }
      await page.screenshot({ path: path.join(output, name + "-" + width + ".png") });
      if (!await dialog.isVisible()) await share.listShot(path.join(output, name + "-list-" + width + ".png"));
    }
    await page.setViewportSize({ width: 1280, height: 800 });
  };
  const { add: addPaths, reviewAndSend } = share;
  const reconnect = async transport => {
    await until(f.state, state => state.state !== "connected", "connection loss is noticed");
    f.set({ visible: true, transport_id: transport });
    return until(f.state, state => state.state === "connected", "same phone returns");
  };
  const evidence = {};
  try {
    fs.mkdirSync(output, { recursive: true });
    const album = "Trip photos";
    const tree = { "Day 1/海辺 beach.jpg": "beach", "Day 1/.hidden note": "hidden", "Day 2/A much longer file name for wrapping checks.txt": "long" };
    for (const [name, text] of Object.entries(tree)) {
      fs.mkdirSync(path.dirname(local(album + "/" + name)), { recursive: true });
      fs.writeFileSync(local(album + "/" + name), text);
    }
    fs.mkdirSync(local(album + "/Empty folder"));
    fs.writeFileSync(local("notes.txt"), "notes");
    await page.goto(f.info.url + "/?token=" + f.info.token);

    // 1. Choose: files and folders combine, picks can be inspected and removed, Back keeps them.
    await click("Send to phone");
    await page.getByRole("heading", { name: "Share with your phone" }).waitFor();
    assert.equal(await page.locator('[data-key="nav-share"]').getAttribute("aria-current"), "page");
    assert.equal(await dialog.isVisible(), false, "sending is a workspace, not a dialog");
    assert(await content.locator('[data-key="share-review"]').isDisabled());
    await shots("01-share-empty");
    await addPaths([local(album), local("notes.txt"), local("notes.txt")]);
    assert.equal(await share.rows.count(), 2);
    assert(!(await content.locator(".share-source .share-list").innerText()).includes(f.info.mac), "Mac paths stay out of the list");
    await content.getByRole("button", { name: "Remove notes.txt" }).click();
    assert.equal(await share.rows.count(), 1);
    await addPaths([local("notes.txt")]);
    await share.destination(["Download"]);
    await content.getByText("Phone storage › Download").waitFor();
    await shots("02-share-choose");
    await share.review();
    await page.getByRole("heading", { name: "Ready to send" }).waitFor();
    await content.locator(".review-disclosure summary").click();
    assert.equal(await content.locator(".review-file-list li").count(), 5);
    await shots("03-share-review");
    await click("Back");
    assert.equal(await share.rows.count(), 2);
    const first = await finished(await reviewAndSend(), "completed");
    assert.deepEqual(walk(remote(album)), ["Day 1/", "Day 1/.hidden note", "Day 1/海辺 beach.jpg", "Day 2/",
      "Day 2/A much longer file name for wrapping checks.txt", "Empty folder/"]);
    for (const [name, text] of Object.entries(tree)) assert.equal(fs.readFileSync(remote(album + "/" + name), "utf8"), text);
    assert.equal(fs.readFileSync(remote("notes.txt"), "utf8"), "notes");
    assert.deepEqual(first.result.items.map(row => row.verification), ["sha256", "sha256", "sha256", "folder", "sha256"]);
    await share.title("Sent to your phone");
    await content.getByText("5 items delivered successfully.").waitFor();
    // Digests and Mac paths are available, but only under Details.
    assert(!(await content.innerText()).includes(f.info.mac));
    assert(!(await content.innerText()).includes(first.result.items[0].sha256));
    await shots("04-share-complete");
    await click("View details");
    await dialog.getByText("5 of 5", { exact: true }).waitFor();
    await dialog.locator(".tool-technical summary").click();
    assert(await dialog.getByText(first.result.items[0].sha256).isVisible());
    await shots("04-share-details");
    await page.keyboard.press("Escape");
    await click("Rescue");

    // 2. The result banner can be dismissed and stays dismissed until there is a new outcome.
    const strip = page.locator("#active-copy .active-strip");
    await strip.getByText("Sent to phone").waitFor();
    await shots("05-result-banner", false);
    const dismiss = strip.getByRole("button", { name: "Dismiss this result" });
    const view = await strip.getByRole("button", { name: "View result" }).boundingBox(), close = await dismiss.boundingBox();
    assert(close.x - (view.x + view.width) < 12 && close.width >= 28, "dismiss sits beside View result");
    await dismiss.focus();
    await page.keyboard.press("Enter");
    await strip.waitFor({ state: "hidden" });
    await click("Files");
    await wait(1800);
    await click("Transfers");
    assert.equal(await strip.count(), 0);
    await page.reload();
    await page.getByRole("heading", { name: "Transfers" }).or(page.getByText("Your phone is ready")).first().waitFor();
    await wait(1200);
    assert.equal(await strip.count(), 0, "a dismissed outcome does not return after reload");
    await click("Transfers");
    assert.equal(await page.locator('[aria-label="Sent to your phone"] .history-row').count(), 1);
    await shots("06-banner-dismissed", false);

    // 3. Verified connection loss during a three-file folder: writes stop, earlier results stay.
    for (const name of ["one.bin", "two.bin", "three.bin"]) {
      fs.mkdirSync(local("Batch"), { recursive: true });
      fs.writeFileSync(local("Batch/" + name), name.repeat(4000));
    }
    await click("Rescue");
    await click("Send to phone");
    await addPaths([local("Batch")]);
    f.set({ drop_on_push: 2 });
    const before = pushes();
    const lostId = await reviewAndSend();
    const lost = await finished(lostId, "interrupted");
    assert.equal(pushes() - before, 2, "no write is issued after the phone is gone");
    assert.deepEqual(lost.result.items.map(row => row.status), ["completed", "pending", "pending"]);
    assert.equal(lost.result.reason, "connection-lost");
    assert.equal(lost.retry, "reconnect");
    assert.deepEqual(walk(remote("Batch")).filter(name => !name.includes(".rescue-")), ["one.bin"]);
    await share.title("Interrupted — phone disconnected");
    const primary = await content.locator(".share-job").innerText();
    assert(!/EOF|adb:|rescue-send-|\/var\/|\/tmp\//.test(primary), "raw transport text stays out of the primary result");
    assert(!primary.includes(f.info.mac));
    await content.getByRole("button", { name: "Retry remaining 2 items" }).and(page.locator(":disabled")).waitFor();
    await content.getByText("Retry becomes available when the same phone is connected and verified again.").waitFor();
    await shots("07-share-interrupted");
    evidence.interrupted = lost.result.items.map(({ label, status, detail }) => ({ label: path.basename(label), status, detail }));

    // 4. The same phone returns: retry becomes available by itself and covers only what is left.
    await until(f.state, state => state.state !== "connected", "connection loss is noticed");
    const stale = (await f.request("/api/advanced/retry", { id: lostId, generation: lost.connection_generation }));
    assert.equal(stale.code, 409);
    // A retry asked for before this page has heard of the new connection is kept when the page catches up.
    let release;
    const held = new Promise(resolve => { release = resolve; });
    await page.route("**/api/state?*", async route => { await held; await route.continue().catch(() => {}); });
    await reconnect(2);
    await content.getByRole("button", { name: "Retry remaining 2 items" }).and(page.locator(":enabled")).waitFor();
    await click("Retry remaining 2 items");
    await page.getByRole("heading", { name: "Ready to send the rest" }).waitFor();
    release();
    await page.unroute("**/api/state?*", { behavior: "wait" });
    await page.getByText("Rescue Simulator · USB connected").first().waitFor();
    await wait(1500);
    assert(await page.getByRole("heading", { name: "Ready to send the rest" }).isVisible(), "the retry review survives the page learning of the reconnection");
    await click("Back");
    await content.getByRole("button", { name: "Retry remaining 2 items" }).and(page.locator(":enabled")).waitFor();
    await shots("08-share-reconnected");
    fs.writeFileSync(local("Batch/added later.bin"), "not part of the reviewed selection");
    await click("Retry remaining 2 items");
    await page.getByRole("heading", { name: "Ready to send the rest" }).waitFor();
    await content.locator(".review-disclosure summary").click();
    assert.deepEqual(await content.locator(".review-file-list strong").allInnerTexts(), ["Batch/three.bin", "Batch/two.bin"].sort());
    await content.getByText("1 item already confirmed").waitFor();
    await shots("08-share-retry-review");
    const again = pushes();
    const retried = await finished(await share.send(), "completed");
    assert.equal(pushes() - again, 2, "confirmed files are not sent twice");
    assert.deepEqual(walk(remote("Batch")), ["one.bin", "three.bin", "two.bin"], "nothing new joins the reviewed folder and staging is removed");
    for (const name of ["one.bin", "two.bin", "three.bin"]) assert.deepEqual(fs.readFileSync(remote("Batch/" + name)), fs.readFileSync(local("Batch/" + name)));
    assert.equal(retried.result.items.length, 3);
    assert.equal(retried.attempt, 2);
    assert.equal((await get(lostId)).retry, undefined, "a retried attempt is not offered again");
    await share.title("Sent to your phone");
    await content.getByText("3 files delivered successfully.").waitFor();
    await shots("09-share-retry-complete");

    // 5. A write whose outcome was never confirmed is checked on the phone, not sent again.
    const generation = async () => (await f.state()).connection_generation;
    const api = async (paths, expected, prepare = () => {}) => {
      const review = await f.request("/api/outbound/review", { generation: await generation(), action: "send", paths, phone: "/sdcard/Download" });
      assert.equal(review.code, 200, JSON.stringify(review.json));
      prepare();
      return finished((await f.request("/api/advanced/start", { review: review.json.review })).json.id, expected);
    };
    const retry = async (id, expected) => {
      const review = await f.request("/api/advanced/retry", { id, generation: await generation() });
      assert.equal(review.code, 200, JSON.stringify(review.json));
      return [review.json, await finished((await f.request("/api/advanced/start", { review: review.json.review })).json.id, expected)];
    };
    fs.writeFileSync(local("landed.txt"), "landed before the connection closed");
    const unsure = await api([local("landed.txt")], "interrupted", () => f.set({ drop_on_publish: true }));
    assert.equal(unsure.result.items[0].status, "uncertain");
    await reconnect(3);
    const count = pushes();
    const [checked, settled] = await retry(unsure.id, "completed");
    assert.equal(checked.items[0].check, true);
    assert.equal(pushes(), count, "an item already on the phone is confirmed without another write");
    assert.match(settled.result.items[0].detail, /Already on the phone/);
    fs.writeFileSync(local("contested.txt"), "reviewed bytes");
    const contested = await api([local("contested.txt")], "interrupted", () => f.set({ drop_on_publish: true }));
    fs.writeFileSync(remote("contested.txt"), "someone else's bytes");
    await reconnect(4);
    const [, refused] = await retry(contested.id, "failed");
    assert.equal(refused.result.items[0].status, "conflict");
    assert.equal(fs.readFileSync(remote("contested.txt"), "utf8"), "someone else's bytes", "never overwritten");

    // 6. An EOF while the phone is still connected is a file failure, not a disconnect.
    fs.writeFileSync(local("eof-a.txt"), "a");
    fs.writeFileSync(local("eof-b.txt"), "b");
    const eof = await api([local("eof-a.txt"), local("eof-b.txt")], "failed", () => f.set({ eof_push: true }));
    f.set({ eof_push: false });
    assert.deepEqual(eof.result.items.map(row => row.status), ["failed", "failed"]);
    assert(eof.result.items.every(row => !/EOF/.test(row.detail) && /EOF/.test(row.technical)));
    assert.equal(eof.retry, "ready");
    // A source that changed since the review is left out of the retry and reported.
    fs.writeFileSync(local("eof-b.txt"), "changed afterwards");
    const [changed, partial] = await retry(eof.id, "partial");
    assert.deepEqual(changed.skipped.map(name => path.basename(name)), ["eof-b.txt"]);
    assert.equal(fs.readFileSync(remote("eof-a.txt"), "utf8"), "a");
    assert(!fs.existsSync(remote("eof-b.txt")));
    assert.equal(partial.result.items.length, 2);
    evidence.reconciled = settled.result.items[0].detail;
    evidence.conflict = refused.result.items[0].detail;

    // 7. Transfers lists sends with their result and retry.
    await click("Transfers");
    await page.locator('[aria-label="Sent to your phone"] .history-row').first().waitFor();
    await shots("10-transfers", false);
    await click("All activity");
    await dialog.locator(".tools-entry").first().waitFor();
    for (const [width, height] of SIZES) {
      await page.setViewportSize({ width, height });
      const g = await geometry();
      assert(g.height <= 0.81 && g.top >= 20 && g.bottom >= 20, "activity height " + JSON.stringify(g));
    }
    await shots("11-activity");
    await page.keyboard.press("Escape");

    // 8. Every Terminal tab has its own close control with a confirmation.
    await click("Terminal");
    const menu = name => page.getByRole("menuitem", { name, exact: true }).click();
    const tab = name => page.getByRole("tab", { name: new RegExp("^" + name) });
    const closer = name => page.getByRole("button", { name: "Close " + name, exact: true });
    const sessions = async () => (await f.request("/api/terminal/list?summary=1")).json.sessions;
    for (const kind of ["Phone Shell", "Phone Shell", "Mac ADB"]) {
      await click("New tab");
      await menu(kind);
      await wait(500);
    }
    await tab("Phone Shell 2").waitFor();
    await tab("Mac ADB 1").waitFor();
    await until(sessions, rows => rows.filter(row => row.state === "ready").length === 2, "two phone shells");
    assert.equal(await page.locator("#term-tabs .tab-close").count(), 3);
    await shots("12-terminal-tabs", false);
    // Closing an inactive tab asks first, names the tab, and Escape leaves everything alone.
    await closer("Phone Shell 1").click();
    await dialog.getByRole("heading", { name: "Close Phone Shell 1?" }).waitFor();
    assert.equal(await page.evaluate(() => document.activeElement.textContent.trim()), "Cancel");
    await shots("13-terminal-close-confirm");
    await page.keyboard.press("Escape");
    await dialog.waitFor({ state: "hidden" });
    assert.equal(await page.locator("#term-tabs [role=tab]").count(), 3);
    assert.equal(await tab("Mac ADB 1").getAttribute("aria-selected"), "true", "asking does not switch tabs");
    await closer("Phone Shell 1").click();
    await click("Close Tab");
    await tab("Phone Shell 1").waitFor({ state: "detached" });
    assert.deepEqual((await sessions()).map(row => row.state), ["ready"], "the closed shell is gone and the other keeps running");
    assert.equal(await tab("Mac ADB 1").getAttribute("aria-selected"), "true");
    // Keyboard: Delete on a focused tab opens the same confirmation.
    await tab("Phone Shell 2").focus();
    await page.keyboard.press("Delete");
    await dialog.getByRole("heading", { name: "Close Phone Shell 2?" }).waitFor();
    await page.keyboard.press("Enter");
    await dialog.waitFor({ state: "hidden" });
    assert.equal(await page.locator("#term-tabs [role=tab]").count(), 2);
    // A shell from an earlier connection is read-only and can still be closed.
    f.set({ visible: false });
    await tab("Phone Shell 2").filter({ hasText: "Disconnected" }).waitFor();
    await reconnect(5);
    await page.waitForFunction(() => ready());
    await click("New tab");
    await menu("Phone Shell");
    await tab("Phone Shell 3").waitFor();
    await click("Power");
    await shots("14-terminal-power", false);
    await closer("Phone Shell 2").click();
    await dialog.getByText(/earlier connection/).waitFor();
    await click("Close Tab");
    await tab("Phone Shell 2").waitFor({ state: "detached" });
    await until(sessions, rows => rows.length === 1 && rows[0].state === "ready", "no orphaned sessions");
    for (const name of ["Mac ADB 1", "Phone Shell 3"]) {
      await closer(name).click();
      await click("Close Tab");
    }
    await until(sessions, rows => rows.length === 0, "last tab closes its session");
    assert.equal(await page.locator("#term-tabs [role=tab]").count(), 0);
    await click("Basic");
    assert.deepEqual(errors, []);
    fs.writeFileSync(path.join(output, "send-recovery.json"), JSON.stringify(evidence, null, 2));
  } catch (error) {
    await page.screenshot({ path: path.join(output, "failure-send-recovery.png") }).catch(() => {});
    console.error((await page.locator("body").innerText()).slice(-1500));
    throw error;
  } finally {
    await page.close();
    await f.close();
  }
};
