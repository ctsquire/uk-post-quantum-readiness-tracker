const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { pathToFileURL } = require("node:url");
const { test } = require("node:test");
const { chromium } = require("playwright-core");

test("sector values are available by keyboard and hover tooltips dismiss with Escape", async (t) => {
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.goto(pathToFileURL(path.resolve(process.argv[2], "index.html")).href);

  const disclosure = page.locator("details").filter({ has: page.getByText("Show counts by sector", { exact: true }) });
  const table = disclosure.getByRole("table");
  assert.equal(await table.isVisible(), false);
  for (let i = 0; i < 20 && !(await disclosure.locator("summary:focus").count()); i++) {
    await page.keyboard.press("Tab");
    assert.equal(await page.locator("[data-tip]:focus").count(), 0, "segments should not add tab stops");
  }
  assert.equal(await disclosure.locator("summary:focus").count(), 1);
  await page.keyboard.press("Enter");
  assert.ok(await table.isVisible());

  const sector = "Banks and building societies";
  const headings = await table.getByRole("columnheader").allTextContents();
  const row = table.getByRole("row").filter({ has: page.getByRole("rowheader", { name: sector, exact: true }) });
  const cells = await row.getByRole("cell").allTextContents();
  const bar = page.getByRole("img", { name: new RegExp("^" + sector + ",") });
  const tip = page.getByRole("tooltip");
  const segments = bar.locator("[data-tip]");
  const visibleValues = new Map();
  for (const segment of await segments.all()) {
    await segment.hover();
    assert.ok(await tip.isVisible());
    const text = await tip.innerText();
    const heading = headings.slice(1, -1).find((name) => text.startsWith(name + ":") || text.startsWith(name + " ("));
    assert.ok(heading, text);
    visibleValues.set(heading, text.slice(text.lastIndexOf(": ") + 2));
  }
  assert.ok(visibleValues.size > 0);
  assert.ok(cells.includes("0 (0%)"));
  for (const [index, heading] of headings.slice(1, -1).entries()) {
    assert.equal(cells[index], visibleValues.get(heading) ?? "0 (0%)", heading);
  }

  const segment = segments.first();
  await segment.hover();
  const text = await tip.innerText();
  await page.keyboard.press("Escape");
  assert.equal(await tip.isVisible(), false);
  await segment.hover(); // Still inside the dismissed segment.
  assert.equal(await tip.isVisible(), false);
  await page.mouse.move(0, 0);
  await segment.hover();
  assert.ok(await tip.isVisible());
  assert.equal(await tip.innerText(), text);
});

test("website visits stay separate from assessments and older runs show no inferred result", async (t) => {
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.goto(pathToFileURL(path.resolve(process.argv[2], "index.html")).href);
  await page.getByText("Explore 15 sectors").click();
  assert.ok(await page.locator("#sectors ul").isVisible());
  const input = page.locator("#lookup");
  const sector = page.locator("#sector");
  const rows = page.locator("#measurements tbody[data-name]");
  const count = await rows.count();
  assert.ok(count > 0);
  const visits = page.locator("#companies .visit");
  // Hand-reviewed and automatically enrolled websites (docs/website-enrolment.md).
  const entries = JSON.parse(fs.readFileSync(path.resolve(process.argv[2], "data/directory.json"), "utf8")).entries.length;
  assert.ok(entries > 58);
  assert.equal(await visits.count(), entries);
  assert.equal(await visits.getByText("No visit recorded for this run", { exact: true }).count(), entries);
  assert.equal(await visits.locator("time").count(), 0);
  assert.equal(await page.locator("#companies .lv").count(), 0);
  assert.match(await page.locator("#companies").innerText(), /group or support site/);
  const links = await visits.locator("a").evaluateAll(anchors => anchors.map(a => [a.textContent, a.href]));
  assert.equal(links.length, entries);
  for (const [label, href] of links) assert.equal(label, new URL(href).hostname);
  await sector.selectOption("commodity-trading");
  for (const query of ["gLenCoRe", "01170825"]) {
    await input.fill(query);
    const result = page.locator("#companies li:visible");
    assert.equal(await result.count(), 1);
    assert.match(await result.innerText(), /Glencore UK Ltd/);
    assert.equal(await page.locator("#measurements").isVisible(), false);
  }
  await sector.selectOption("manufacturing");
  assert.match(await page.locator("#matches").innerText(), /No matches/);
  assert.equal(await page.locator("#companies").isVisible(), false);
  await input.fill("");
  const pilots = sector.locator('option[data-status="Website visits only"]');
  assert.equal(await pilots.count(), 12);
  for (const option of await pilots.all()) {
    const id = await option.getAttribute("value");
    await sector.selectOption(id);
    const listed = JSON.parse(fs.readFileSync(path.resolve(process.argv[2], "data/directory.json"), "utf8"))
      .entries.filter(e => e.sector === id).length;
    assert.equal(await page.locator("#companies li:visible").count(), listed);
    assert.equal(await page.locator("#measurements").isVisible(), false);
  }
  await sector.selectOption("local-government");
  await input.fill("South Tyneside");
  assert.equal(await page.locator("#companies li:visible .visit a").getAttribute("href"),
    "https://www.southtyneside.gov.uk/");
  await input.fill("Leeds");
  const council = page.locator("#companies li:visible");
  assert.equal(await council.getByText("Local authority record").getAttribute("href"),
    "https://www.planning.data.gov.uk/entity/195");
  assert.equal(await council.locator('a[href*="company-information"]').count(), 0);
  await sector.selectOption("professional-services");
  await input.fill("oc303675");
  assert.match(await page.locator("#companies li:visible").innerText(), /Deloitte LLP/);
  await input.fill("Leeds");
  assert.equal(await page.locator("#companies").isVisible(), false);
  await page.getByText("Clear filters").click();
  assert.equal(await page.locator("#measurements tbody[data-name]:visible").count(), count);
  await input.fill(await rows.first().getAttribute("data-name"));
  assert.ok(await rows.first().locator(":scope > tr.detail").isVisible());
  assert.equal(await page.locator("#companies").isVisible(), false);
});

async function directoryState(page) {
  return page.locator("#directory").evaluate(async root => {
    await new Promise(requestAnimationFrame);
    const visible = selector => root.querySelector(selector).checkVisibility();
    return {
      query: root.querySelector("#lookup").value,
      sector: root.querySelector("#sector").value,
      rows: Array.from(root.querySelectorAll("[data-name]"))
        .filter(row => row.checkVisibility())
        .map(row => row.querySelector("strong a")?.getAttribute("href") ?? row.dataset.name),
      websites: visible("#companies h3"),
      assessments: visible("#measurements h3"),
      skip: visible("#skip-directory a"),
      status: root.querySelector("#matches").innerText,
    };
  });
}

test("Back restores directory results with the search and sector controls", async t => {
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const url = pathToFileURL(path.resolve(process.argv[2], "index.html")).href + "#directory";
  for (const width of [1280, 390]) {
    const page = await browser.newPage({ offline: true, viewport: { width, height: 844 } });
    await page.goto(url);
    const all = await directoryState(page);
    assert.equal(all.query, "");
    assert.equal(all.sector, "");
    assert.ok(all.websites && all.assessments && all.skip);
    assert.ok(all.status);
    assert.equal(all.rows.length, await page.locator("#directory [data-name]").count());

    const input = page.locator("#lookup");
    const sector = page.locator("#sector");
    const reset = page.locator("#reset-filter");
    for (const [query, selection, group] of [
      ["Glencore", "", "glencore"],
      ["", "commodity-trading", "glencore"],
      ["Shell", "commodity-trading", "shell"],
    ]) {
      if (query) await input.fill(query);
      if (selection) await sector.selectOption(selection);
      const filtered = await directoryState(page);
      if (group === "shell") assert.deepEqual(filtered.rows, ["group/shell.html"]);
      const link = page.locator(`#companies a[href="group/${group}.html"]:visible`).first();
      await link.click();
      await page.waitForURL(`**/group/${group}.html`);
      const destination = page.url();
      await page.goBack();
      assert.equal(page.url(), url);
      assert.deepEqual(await directoryState(page), filtered);
      await page.goForward();
      assert.equal(page.url(), destination);
      await page.goBack();
      assert.equal(page.url(), url);
      assert.deepEqual(await directoryState(page), filtered);

      // Simulate a cached page whose controls are restored silently after pageshow.
      await input.fill("no such company");
      assert.equal((await directoryState(page)).rows.length, 0);
      await sector.selectOption("manufacturing");
      await reset.focus();
      const scroll = await page.evaluate(({ query, selection }) => {
        window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
        document.querySelector("#lookup").value = query;
        document.querySelector("#sector").value = selection;
        return window.scrollY;
      }, { query, selection });
      assert.deepEqual(await directoryState(page), filtered);
      assert.ok(await reset.evaluate(button => button === document.activeElement));
      assert.equal(await page.evaluate(() => window.scrollY), scroll);
      await reset.click();
      assert.deepEqual(await directoryState(page), all);
      assert.ok(await input.evaluate(field => field === document.activeElement));
    }
    await page.close();
  }
});
