const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright-core");

async function checkHistory(page, runs) {
  const history = page.locator("#paired-history");
  const table = history.getByRole("table");
  assert.equal(await table.isVisible(), false);
  await history.locator("summary").press("Enter");
  assert.ok(await table.isVisible());
  const rows = await table.locator("tbody tr").evaluateAll(rows =>
    rows.map(row => Array.from(row.cells, cell => cell.innerText.trim())));
  const expected = runs.map(({ run_id, comparison: c }) => [
    run_id, c.total, c.paired, c.both, c.website_only, c.mail_only,
    c.neither, c.no_mail, c.inconclusive, c.both_all_mail,
  ].map(String));
  assert.deepEqual(rows, expected);

  // A narrow screen must still allow reading the last columns without a mouse.
  const region = history.getByRole("region");
  if (await region.evaluate(el => el.scrollWidth > el.clientWidth)) {
    await page.keyboard.press("Tab");
    assert.ok(await region.evaluate(el => el === document.activeElement));
    await page.keyboard.press("ArrowRight");
    await page.waitForFunction(() => document.querySelector("#paired-history [role=region]").scrollLeft > 0);
  }
}

test("research navigation, keyboard history, exports and empty state in both themes", async t => {
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const site = path.resolve(process.argv[2]);
  const empty = path.resolve(process.argv[3]);
  const read = dir => JSON.parse(fs.readFileSync(path.join(dir, "data/research.json"), "utf8"));
  const { runs } = read(site);
  assert.ok(runs.length);
  assert.deepEqual(read(empty).runs, []);
  for (const width of [320, 1280]) {
    const page = await browser.newPage({ offline: true, viewport: { width, height: 800 } });
    const errors = [];
    page.on("pageerror", e => errors.push(e.message));
    const fits = async () => assert.ok(await page.evaluate(() =>
      document.documentElement.scrollWidth <= innerWidth), page.url() + " at " + width + "px");
    const backgrounds = new Set();
    for (const colorScheme of ["light", "dark"]) {
      await page.emulateMedia({ colorScheme });
      await page.goto(pathToFileURL(path.join(site, "index.html")).href);
      await page.locator('a[href="research.html"]').first().press("Enter");
      await page.waitForURL("**/research.html");
      backgrounds.add(await page.locator("body").evaluate(el => getComputedStyle(el).backgroundColor));
      assert.equal(await page.locator("main h1").count(), 1);
      for (const id of ["comparison", "history", "providers", "algorithms", "sectors", "methods", "downloads"]) {
        assert.ok(await page.locator("#" + id).isVisible(), id);
      }
      if (!runs.at(-1).comparison.paired) {
        assert.match(await page.locator("#comparison").innerText(), /No conclusive comparisons/);
      }
      for (const ext of ["csv", "json"]) {
        const file = "data/research." + ext;
        assert.ok(await page.locator(`a[download][href="${file}"]`).isVisible(), file);
        assert.ok(fs.statSync(path.join(site, file)).size);
      }
      await fits();
      await checkHistory(page, runs);
      for (const details of await page.locator("details").all()) {
        if (!(await details.evaluate(el => el.open))) await details.locator(":scope > summary").press("Enter");
      }
      await fits();
      await page.addStyleTag({ content: "body { font-family: monospace; font-size: 20px }" });
      await fits();
      await page.locator('a[href="paired-coverage.html"]').first().press("Enter");
      await page.waitForURL("**/paired-coverage.html");
      const report = JSON.parse(fs.readFileSync(path.join(site, "data/paired-coverage.json"), "utf8"));
      const latest = runs.at(-1).comparison;
      assert.ok((await page.locator("#overview").innerText()).includes(latest.paired + " of " + latest.total));
      for (const id of ["sectors", "history", "evidence", "infrastructure", "downloads"]) {
        assert.ok(await page.locator("#" + id).isVisible(), id);
      }
      for (const ext of ["csv", "json"]) {
        assert.ok(await page.locator('a[download][href="data/paired-coverage.' + ext + '"]').isVisible());
      }
      for (const summary of await page.locator("details > summary").all()) await summary.press("Enter");
      assert.equal(await page.locator("#history details tbody tr").count(), runs.length);
      const reviews = page.locator(".reviews tbody tr");
      assert.equal(await reviews.count(), report.evidence.length);
      const entries = await reviews.evaluateAll(rows => rows.map(row => ({
        source: row.querySelector("th a").getAttribute("href"),
        identifier: row.querySelector("th .small")?.textContent || "",
        identity: row.querySelector("td a")?.getAttribute("href") || "",
      })));
      assert.deepEqual(entries, report.evidence.map(row => ({
        source: row.source, identifier: row.register_id || "", identity: row.identity_source || "",
      })));
      await fits();
      await page.addStyleTag({ content: "body { font-family: monospace; font-size: 20px }" });
      await fits();
      await page.goto(pathToFileURL(path.join(empty, "paired-coverage.html")).href);
      assert.match(await page.locator("main").innerText(), /No scans have run yet/);
      assert.equal(await page.locator("#history").count(), 0);
      await fits();
      await page.goto(pathToFileURL(path.join(empty, "research.html")).href);
      assert.match(await page.locator("main").innerText(), /No scans have run yet/);
      assert.equal(await page.locator("#paired-history").count(), 0);
      await fits();
    }
    assert.equal(backgrounds.size, 2);
    assert.deepEqual(errors, []);
    await page.close();
  }
});
