// Drive the Share workspace the way an operator does. Shared by the browser regressions.
const assert = require("node:assert/strict");

module.exports = page => {
  const content = page.locator("#content");
  const click = name => page.getByRole("button", { name, exact: true }).click();
  const share = {
    content,
    rows: content.locator(".share-source .share-row"),
    open: async () => { await page.locator('[data-key="nav-share"]').click(); await content.locator(".share-page").waitFor(); },
    // The pasted-path entry is the whole selector where no native picker exists, and optional on macOS.
    add: async paths => {
      const field = page.locator("#share-paths"), before = await share.rows.count();
      if (!await field.isVisible()) await content.locator(".share-manual summary").click();
      await field.fill(paths.join("\n"));
      await click("Add paths");
      await page.waitForFunction(count => document.querySelectorAll(".share-source .share-row").length >= count &&
        ![...document.querySelectorAll(".share-source .share-meta")].some(node => node.textContent === "Checking…"), Math.max(before, 1));
    },
    destination: async names => {
      await click("Change");
      await content.locator(".share-browser").waitFor();
      await content.getByRole("button", { name: "Phone storage", exact: true }).click().catch(() => {});
      for (const name of names) {
        await content.locator(".share-folder").filter({ hasText: new RegExp("^" + name + "$") }).click();
        await content.locator('.breadcrumbs [aria-current="location"]').filter({ hasText: name }).waitFor();
      }
      await content.locator('[data-key="share-browse-choose"]:enabled').click();
      await content.locator(".share-destination").waitFor();
    },
    review: async () => {
      await content.locator('[data-key="share-review"]:enabled').click();
      await content.locator('[data-key="share-send"]').waitFor();
    },
    // Returns the operation id the server accepted for this exact review.
    send: async () => {
      const response = page.waitForResponse(r => r.url().endsWith("/api/advanced/start"));
      await content.locator('[data-key="share-send"]:enabled').click();
      const { id } = await (await response).json();
      assert(id, "the reviewed send starts");
      await content.locator(".share-job").waitFor();
      return id;
    },
    reviewAndSend: async () => { await share.review(); return share.send(); },
    title: text => content.locator(".share-title").filter({ hasText: text }).waitFor(),
    // The page scrolls as one region, never sideways, and its actions stay clear of the edges.
    geometry: () => content.evaluate(el => {
      const page = el.querySelector(".share-page").getBoundingClientRect();
      const buttons = [...el.querySelectorAll(".share-page .button")].filter(node => node.getClientRects().length).map(node => node.getBoundingClientRect());
      // A name that wraps while it has under half of its row has been placed in the wrong column.
      const rows = [...el.querySelectorAll(".share-row, .share-children li:not(.share-children), .share-reviewed .manifest-file")].filter(node => node.getClientRects().length);
      const squeezed = [], misplaced = [];
      for (const row of rows) {
        const name = row.querySelector(".share-name, .manifest-file > div, :scope > div"), label = name?.querySelector("strong") || name;
        if (!name) continue;
        const box = name.getBoundingClientRect(), outer = row.getBoundingClientRect(), text = label.textContent.trim().slice(0, 40);
        const lines = label.getBoundingClientRect().height / parseFloat(getComputedStyle(label).lineHeight);
        if (box.width < 24 || lines > 1.5 && box.width < outer.width * .5) squeezed.push(text + " " + Math.round(box.width) + "/" + Math.round(outer.width));
        const mark = row.querySelector(".entry-icon")?.getBoundingClientRect(), meta = row.querySelector(".share-meta")?.getBoundingClientRect();
        const remove = row.querySelector(":scope > .icon-button:last-child")?.getBoundingClientRect();
        if (mark && mark.right > box.left + 1 || remove && (remove.left < box.right - 1 || remove.right > outer.right) ||
          meta && meta.top >= box.bottom - 1 && Math.abs(meta.left - box.left) > 1 || meta && meta.top < box.bottom - 1 && meta.left < box.right - 1) misplaced.push(text);
      }
      return { squeezed, misplaced, overflow: el.scrollWidth > el.clientWidth + 1,
        nested: [...el.querySelectorAll(".share-page *")].filter(node => node.tagName !== "TEXTAREA" && node.scrollHeight > node.clientHeight + 1 &&
          /auto|scroll/.test(getComputedStyle(node).overflowY)).length,
        edge: Math.min(...buttons.map(box => Math.min(box.left - page.left, page.right - box.right)), 99),
        clipped: buttons.filter(box => box.right > innerWidth || box.left < 0).length };
    }),
    // Evidence only: a second capture with the list in view when the first screen ends above it.
    listShot: async file => {
      const list = content.locator(".share-reviewed .share-list, .share-source .share-list").first();
      if (!await list.count() || (await list.boundingBox()).y + 110 < page.viewportSize().height) return;
      await list.evaluate(node => node.scrollIntoView({ block: "center" }));
      await page.screenshot({ path: file });
      await content.evaluate(el => el.scrollTo(0, 0));
    },
    check: async name => {
      const g = await share.geometry();
      assert(!g.overflow && !g.nested && !g.clipped && g.edge >= 12 && !g.squeezed.length && !g.misplaced.length, name + " layout " + JSON.stringify(g));
    },
  };
  return share;
};
