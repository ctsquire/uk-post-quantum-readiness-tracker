const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright-core");

test("keyboard filtering, review decisions and download at 320px", async t => {
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const page = await browser.newPage({ offline: true, viewport: { width: 320, height: 720 } });
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  await page.goto(pathToFileURL(path.resolve(process.argv[2], "coverage.html")).href);
  const count = await page.locator("article").count();
  assert.equal(await page.locator("#sector option").count(), 16);
  await page.locator("#sector").selectOption({label:"Local government"});
  await page.locator("#sector").focus();
  await page.keyboard.press("Tab");
  await page.keyboard.press("End");
  assert.equal(await page.locator("#nation").inputValue(), "Wales");
  const visible = page.locator("article:visible");
  assert.equal(await visible.count(), 1);
  await visible.locator("summary").focus();
  await page.keyboard.press("Enter");
  assert.equal(await visible.locator("li:visible").count(), 22);
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
  await page.addStyleTag({content:"body { font-family:monospace; font-size:20px }"});
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
  await page.getByRole("button", {name:"Clear filters"}).click();
  await page.waitForFunction(n => document.querySelectorAll("article:not([hidden])").length === n, count);
  assert.equal(await page.locator("a[download]").first().getAttribute("href"), "data/coverage.json");
  assert.deepEqual(errors, []);
});

test("follow the trading pilot through the register, sector, groups and comparison", async t => {
  const site = path.resolve(process.argv[2]);
  const read = name => JSON.parse(fs.readFileSync(path.join(site, "data", name + ".json"), "utf8"));
  const trading = row => row.sector === "commodity-trading";
  const register = read("registers").registers.find(trading);
  const coverage = read("coverage");
  const pilot = coverage.cohorts.find(trading);
  const daily = read("daily");
  const info = daily.sectors[register.sector];
  const entries = read("directory").entries.filter(e => pilot.members.some(m => m.tracker_id === e.id));
  const browser = await chromium.launch({channel:"chrome"});
  t.after(() => browser.close());

  async function decision(card, entry) {
    const text = await card.innerText();
    assert.ok(text.includes(entry.id));
    assert.ok(text.includes("Review · "+register.as_of+" · "+register.review_states[entry.id]));
    assert.ok(text.includes(register.filings[entry.id].finding));
    assert.match(text, /unscored pilot.*do not transfer to affiliates/);
    const visit = entry.history.at(-1).visit;
    if (visit) assert.ok(text.includes(visit.at.slice(11,19)+" UTC"));
    else assert.match(text, /No visit recorded for this run/);
  }

  for (const width of [320, 1280]) {
    const page = await browser.newPage({offline:true, viewport:{width, height:800}});
    const fits = async () => assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    await page.goto(pathToFileURL(path.join(site,"coverage.html")).href);
    await page.locator("#sector").selectOption({label:"Energy and commodity trading"});
    const card = page.locator("article:visible");
    assert.equal(await card.getAttribute("id"), register.sector);
    const text = await card.innerText();
    assert.ok(text.includes("Pilot sample · "+pilot.as_of));
    assert.ok(text.includes(pilot.included+" included in pilot"));
    assert.ok(text.includes("Trading register · "+register.as_of));
    assert.ok(text.includes(info.visits+" with a matching visit"));
    assert.ok(text.includes(coverage.visits_collected ? pilot.recorded+" of "+pilot.website+" pilot visits recorded" : "Visits not collected"));
    assert.equal(await card.locator('a[href="sector/commodity-trading.html"]').count(), 1);
    await fits();
    await card.locator('a[href="registers.html#commodity-trading"]').click();
    const section = page.locator("#commodity-trading");
    const evidence = await section.locator(".daily").innerText();
    for (const part of [register.counts.candidates.toLocaleString("en-GB")+" overlapping source records",
      "number of UK traders is unknown", info.members+" eligible companies",
      (register.counts.pending-info.pending_review)+" awaiting a directory entry",
      info.pending_review+" awaiting eligibility review", "Eligible companies · run "+daily.date,
      info.assessed+" assessed", "Unscored pilot · "+pilot.as_of]) assert.ok(evidence.includes(part), part);
    assert.equal(await section.locator('a[href="coverage.html#commodity-trading"]').count(), 1);
    await section.locator('a[href="sector/commodity-trading.html"]').click();
    assert.equal(await page.locator('a[href="../coverage.html#commodity-trading"]').count(), 1);
    assert.equal(entries.length, pilot.website);
    for (const entry of entries) {
      const row = page.locator(".entry").filter({hasText:entry.id});
      await decision(row, entry);
      await fits();
      await row.locator('a[href="../group/'+entry.group_id+'.html"]').click();
      await decision(page.locator(".entry").filter({hasText:entry.id}), entry);
      await fits();
      await page.goBack();
    }
    await page.goto(pathToFileURL(path.join(site, "compare.html")).href+"#"+
      entries.map(e => "org=visit:"+e.id).join("&"));
    for (const entry of entries) await decision(page.locator('article[data-id="visit:'+entry.id+'"]'), entry);
    await fits();
    await page.close();
  }
});
