const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { execFileSync } = require("node:child_process");
const { fixture, until } = require("./browser_fixture.cjs");

module.exports = async (browser, output) => {
  const f = await fixture(".", { largeCatalog: false });
  const page = await browser.newPage({ viewport: { width: 660, height: 600 } });
  page.setDefaultTimeout(9000);
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  const dialog = page.locator("#dialog");
  const click = name => page.getByRole("button", { name, exact: true }).click();
  const submit = () => dialog.locator('button[type="submit"]').click();
  const local = name => path.join(f.info.mac, name);
  const remote = name => path.join(f.phone, "sdcard/Download", name);
  const get = async id => (await f.request("/api/operations?id=" + id)).json.operations[0];
  const finished = async (id, expected = "completed") => {
    const op = await until(() => get(id), row => ["completed","partial","failed","cancelled","interrupted"].includes(row.state), id);
    assert.equal(op.state, expected, JSON.stringify(op));
    return op;
  };
  const capture = async name => {
    assert(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth && el.getBoundingClientRect().bottom <= innerHeight));
    await page.screenshot({ path: path.join(output, name + ".png") });
  };
  const start = async () => {
    const response = page.waitForResponse(r => r.url().endsWith("/api/advanced/start"));
    await submit();
    const result = await (await response).json();
    assert(result.id, JSON.stringify(result));
    return finished(result.id);
  };
  try {
    fs.mkdirSync(local("Album/Nested"), { recursive: true });
    fs.mkdirSync(local("Empty folder"));
    const name = "Album/Nested/夜 song.txt";
    fs.writeFileSync(local(name), "fixture bytes");
    fs.writeFileSync(local("second.txt"), "second");
    execFileSync("python3", ["tests/synthetic_apk.py", f.info.mac]);
    await page.goto(f.info.url + "/?token=" + f.info.token);
    await click("Send to phone");
    const field = page.locator("#local-paths");
    // The pasted-path entry is the whole selector where no native picker exists, and optional on macOS.
    const add = async paths => {
      if (!await field.isVisible()) await dialog.locator(".pick-manual summary").click();
      await field.fill(paths.join("\n"));
      await click("Add paths");
    };
    await add([local("Album"), local("Empty folder"), local("second.txt")]);
    await click("Browse…");
    await dialog.getByRole("button", {name:"Download", exact:true}).click();
    await until(() => dialog.locator("[name=phone]").inputValue(), v => v.endsWith("/Download"), "destination");
    await submit();
    await page.locator('[data-kind="advanced-review"]').waitFor();
    await capture("review-send");
    await dialog.locator(".panel-back").click();
    assert.deepEqual(await dialog.locator(".pick-row strong").allInnerTexts(), ["Album", "Empty folder", "second.txt"]);
    await submit();
    await page.locator('[data-kind="advanced-review"]').waitFor();
    const sent = await start();
    assert.match(sent.result.items[0].detail, /SHA-256 matched/);
    assert.deepEqual(fs.readFileSync(remote(name)), fs.readFileSync(local(name)));
    assert.equal(fs.readFileSync(remote("second.txt"), "utf8"), "second");
    assert(fs.statSync(remote("Empty folder")).isDirectory());
    await dialog.getByText("3 of 3", { exact: true }).waitFor();
    await capture("sent");
    await page.keyboard.press("Escape");
    await click("Tools");
    await click("Install apps");
    await add([local("one.apk"), local("two.apk")]);
    await submit();
    await page.locator('[data-kind="advanced-review"]').waitFor();
    await capture("review-install");
    const installed = await start();
    assert.equal(installed.result.items.length, 2);
    await dialog.getByText(/Package Manager verified/).first().waitFor();
    await page.keyboard.press("Escape");
    await page.setViewportSize({ width: 1280, height: 800 });
    await click("Power");
    await click("New tab");
    await page.locator('[data-act="mac-authorize"]').click();
    const line = async (kind, value) => {
      const box = page.getByRole("textbox", { name: "Mac ADB " + kind });
      await box.fill(value);
      await box.press("Enter");
    };
    const run = async (cmd, text) => {
      await line("prompt", cmd);
      await line("confirmation", "yes");
      await page.locator("#terminal-transcript").filter({ hasText: text }).waitFor();
      assert(await page.getByRole("textbox", { name: "Mac ADB prompt" }).isVisible());
    };
    await line("confirmation", "yes");
    await run('install-multiple "' + local("base.apk") + '" "' + local("split.apk") + '"', "Package Manager verified version 17 · 2 APK");
    await run('install "' + local("three.apk") + '"', "Package Manager verified version 17 · 1 APK");
    await run('push "' + local(name) + '" "/sdcard/Download/"', "SHA-256 matched");
    assert.equal(fs.readFileSync(remote("夜 song.txt"), "utf8"), "fixture bytes");
    await page.screenshot({ path: path.join(output, "outbound-terminal.png") });
    assert.deepEqual(JSON.parse(fs.readFileSync(f.info.state)).installed["org.fixture.base"], [17, ["base", "config.en"]]);
    const generation = (await f.state()).connection_generation;
    const send = { generation, action: "send", paths: [local("second.txt")], phone: "/sdcard/Download" };
    const review = async (data, code = 200) => {
      const response = await f.request("/api/outbound/review", data);
      assert.equal(response.code, code, JSON.stringify(response.json));
      return response.json.review;
    };
    const execute = async (token, expected) => {
      const result = await f.request("/api/advanced/start", { review: token });
      assert(result.json.id, JSON.stringify(result));
      assert.equal((await f.request("/api/advanced/start", { review: token })).code, 400);
      return finished(result.json.id, expected);
    };
    await review({ ...send, phone: "/sdcard/Android/data" }, 400);
    await review({ ...send, phone: "/sdcard/../data" }, 400);
    await review({ ...send, generation: generation - 1 }, 409);
    const install = { generation, action: "install", paths: [local("one.apk")] };
    await review({ ...install, paths: [local("split.apk")] }, 400);
    fs.writeFileSync(local("bad.apk"), "broken");
    await review({ ...install, paths: [local("bad.apk")] }, 400);
    // The primary line is plain language. Android's own code stays available under Details.
    for (const [file, reason, code] of [["one", /Already installed/], ["denied", /policy denied/, /USER_RESTRICTED/]]) {
      const op = await execute(await review({ ...install, paths: [local(file + ".apk")] }), "failed");
      assert.match(op.result.items[0].detail, reason);
      assert.doesNotMatch(op.result.items[0].detail, /INSTALL_FAILED/);
      if (code) assert.match(op.result.items[0].technical, code);
    }
    f.set({ wrong_version: true });
    for (const reason of ["UPDATE_INCOMPATIBLE", "VERSION_DOWNGRADE", "MISSING_SPLIT", "NO_MATCHING_ABIS", "INSUFFICIENT_STORAGE"]) {
      f.set({ reject_install: "INSTALL_FAILED_" + reason });
      const op = await execute(await review({ ...install, paths: [local("denied.apk")] }), "failed");
      assert(op.result.items[0].technical.includes(reason) && !op.result.items[0].detail.includes(reason));
    }
    f.set({ reject_install: "" });
    const ambiguous = await execute(await review({ ...install, paths: [local("ambiguous.apk")] }), "failed");
    assert.match(ambiguous.result.items[0].detail, /unconfirmed/);
    fs.writeFileSync(local("fresh.txt"), "original");
    const single = { ...send, paths: [local("fresh.txt")] };
    const token = await review(single);
    assert.equal((await f.request("/api/advanced/start", { review: token, phone: "/sdcard" })).code, 400);
    fs.writeFileSync(local("fresh.txt"), "changed");
    assert.match((await execute(token, "failed")).result.items[0].detail, /changed/);
    for (const key of ["deny_send", "corrupt_push"]) {
      f.set({ [key]: true });
      await execute(await review(single), "failed");
      assert(!fs.existsSync(remote("fresh.txt")));
      f.set({ [key]: false });
    }
    fs.writeFileSync(remote("second.txt"), "unrelated");
    f.set({ no_sha: true });
    const partial = await execute(await review({ ...send, paths: [...send.paths, ...single.paths] }), "partial");
    assert.equal(fs.readFileSync(remote("second.txt"), "utf8"), "unrelated");
    assert.match(partial.result.items[1].detail, /Size matched only/);
    const retry = (await f.request("/api/advanced/retry", { id: partial.id, generation })).json;
    assert.equal(retry.selection.length, 1);
    assert.match(retry.selection[0], /second.txt/);
    f.set({ push_delay: 7, no_sha: false });
    const large = local("large payload.bin");
    fs.writeFileSync(large, Buffer.alloc(12 * 1024 * 1024, 37));
    const previous = f.adbLog().length;
    await line("prompt", 'push "' + large + '" "/sdcard/Download/"');
    await line("confirmation", "yes");
    await until(() => f.adbLog().slice(previous), logs => logs.some(s => s.includes('"push"')), "delayed push");
    await page.getByRole("textbox", { name: "Mac ADB prompt" }).press("Control+c");
    await page.locator("#terminal-transcript").filter({ hasText: "Send to phone · Cancelled" }).waitFor();
    assert(!fs.existsSync(remote("large payload.bin")));
    f.set({ push_delay: 0 });
    await execute(await review({ ...send, paths: [large] }), "completed");
    assert.deepEqual(fs.readFileSync(remote("large payload.bin")), fs.readFileSync(large));
    fs.writeFileSync(local("return.txt"), "same phone only");
    const reselect = { ...send, paths: [local("return.txt")] };
    const stale = await review(reselect);
    const restart = await review(reselect);
    f.set({ push_delay: 12 });
    const checkpoint = f.adbLog().length;
    const interrupted = (await f.request("/api/advanced/start", { review: restart })).json.id;
    await until(() => f.adbLog().slice(checkpoint), logs => logs.some(s => s.includes('"push"')), "disconnect during push");
    f.set({ visible: false });
    await until(f.state, s => s.state === "reconnecting", "loss");
    await finished(interrupted, "interrupted");
    assert(!fs.existsSync(remote("return.txt")));
    f.set({ visible: true, transport_id: 2, push_delay: 0 });
    const back = await until(f.state, s => s.state === "connected", "same phone");
    assert.notEqual(back.connection_generation, generation);
    assert.equal((await f.request("/api/advanced/start", { review: stale })).code, 409);
    const again = await f.request("/api/advanced/retry", { id: interrupted, generation: back.connection_generation });
    await execute(again.json.review, "completed");
    assert.equal(fs.readFileSync(remote("return.txt"), "utf8"), "same phone only");
    await f.request("/api/disconnect", {});
    f.set({ transport_id: 3, props: { "ro.serialno": "DIFFERENT-PHONE" } });
    assert.equal((await f.request("/api/connect", { serial: "SIMULATOR-001" })).code, 200);
    const wrong = await f.request("/api/advanced/retry", { id: partial.id, generation: (await f.state()).connection_generation });
    assert.equal(wrong.code, 409);
    assert.match(wrong.json.error, /original verified phone/);
    assert.deepEqual(errors, []);
  } catch (error) {
    console.error((await page.locator("body").innerText()).slice(-1250));
    throw error;
  } finally {
    await page.close();
    await f.close();
  }
};
