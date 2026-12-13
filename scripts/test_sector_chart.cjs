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

test("reviewed affiliations are searchable separately on desktop and mobile", async (t) => {
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  for (const dir of process.argv.slice(2)) {
    for (const width of [1280, 360]) {
      const page = await browser.newPage({ viewport: { width, height: 800 } });
      await page.goto(pathToFileURL(path.resolve(dir, "index.html")).href);
      const input = page.locator("#lookup");
      const sector = page.locator("#sector");
      const matches = page.locator("#matches");
      const members = page.locator("[data-affiliation]:visible");
      const groups = page.locator(".group-card:visible");
      const report = JSON.parse(fs.readFileSync(path.resolve(dir, "data/directory.json"), "utf8"));
      for (const { id } of report.sectors) {
        await sector.selectOption(id);
        const expected = report.group_evidence.flatMap(g => g.members).filter(m => m.sector === id);
        assert.ok(expected.length > 0, id);
        assert.equal(await members.count(), expected.length, id);
        assert.equal(await members.locator("[data-member-sector]:visible").count(), expected.length, id);
      }
      await sector.selectOption("");
      await input.fill("01672070");
      assert.equal(await members.count(), 1);
      assert.equal(await members.locator("a:visible").count(), 2);
      assert.match(await matches.innerText(), /Group affiliations: 1 ·/);
      await sector.selectOption("transport");
      assert.equal(await members.locator("a:visible").count(), 1);
      assert.match(await members.locator("a:visible").getAttribute("href"), /sector\/transport.html/);
      await sector.selectOption("central-government");
      await input.fill("Law Officers' Departments");
      assert.equal(await members.count(), 4);
      await sector.selectOption("education");
      await input.fill("10031982");
      assert.match(await members.innerText(), /BPP University Limited/);
      await sector.selectOption("telecommunications");
      await input.fill("04780736");
      assert.match(await members.innerText(), /Joint venture/);
      await sector.selectOption("commodity-trading");
      for (const [query, name] of [
        ["MERCURIA EUROPE TRADING LIMITED", "Mercuria Europe Trading Limited"],
        ["08177676", "Mercuria Europe Trading Limited"],
        ["01788823", "Glencore Commodities Ltd"],
        ["Glencore Energy UK Ltd", "Glencore Energy UK Ltd."],
        ["04542769", "Glencore Energy UK Ltd."],
      ]) {
        await input.fill(query);
        assert.equal(await groups.count(), 1);
        assert.equal(await members.count(), 1);
        assert.ok((await members.innerText()).includes(name));
        assert.match(await matches.innerText(), /Group affiliations: 1 · Websites listed: 0 · Tracker organisations shown: 0/);
        assert.equal(await page.locator("#companies, #measurements").filter({ visible: true }).count(), 0);
        assert.match(await groups.innerText(), /No group website observation/);
        assert.ok(await groups.evaluate(el => el.getBoundingClientRect().right <= innerWidth));
      }
      await input.fill("gLenCoRe");
      assert.equal(await members.count(), 2);
      assert.equal(await groups.count(), 1);
      assert.match(await matches.innerText(), /Group affiliations: 2 · Websites listed: 1/);
      await input.fill("01170825");
      assert.equal(await members.count(), 0);
      assert.match(await matches.innerText(), /Group affiliations: 0 · Websites listed: 1/);
      await input.fill("Mercuria");
      await sector.selectOption("banks-and-building-societies");
      assert.match(await matches.innerText(), /No matches/);
      assert.equal(await groups.count(), 0);
      await page.locator("#reset-filter").click();
      assert.equal(await sector.inputValue(), "");
      await input.fill("mercuria");
      await groups.getByText("Group evidence and sources").click();
      assert.equal(await page.locator("h1").innerText(), "Mercuria");
      assert.match(await page.locator("main").innerText(), /No group website observation recorded/);
      await page.close();
    }
  }
});
