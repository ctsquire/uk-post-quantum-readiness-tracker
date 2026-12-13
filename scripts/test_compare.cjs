const assert = require("node:assert/strict");
const path = require("node:path");
const { test } = require("node:test");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright-core");

const pending = [
  ["08177676", "Mercuria Europe Trading Limited"],
  ["01788823", "Glencore Commodities Ltd"],
  ["04542769", "Glencore Energy UK Ltd."],
  ["03634752", "Shell Trading International Limited"],
];

for (const file of ["index.html", "compare.html"]) {
  test(`${file} finds reviewed filings separately from measurements`, async t => {
    const browser = await chromium.launch({ channel: "chrome" });
    t.after(() => browser.close());
    const page = await browser.newPage({ offline: true });
    const errors = [];
    page.on("pageerror", error => errors.push(error.message));
    const compare = file === "compare.html";
    const url = pathToFileURL(path.resolve(process.argv[2], file)).href + (compare ? "" : "#directory");
    await page.goto(url);
    const input = page.locator("#lookup");
    const sector = page.locator("#sector");
    const status = page.locator('#matches[role="status"]');
    const filings = page.locator("[data-legal-name]:visible");
    const direct = page.locator(compare ? "#results button" : "#companies li:visible");
    await sector.selectOption("commodity-trading");
    for (const [number, name] of pending) {
      for (const query of [`  ${number}  `, " " + name.replace(" ", "   ").replace("e", "E") + " "]) {
        await input.fill(query);
        assert.equal(await filings.count(), 1, query);
        const text = await filings.innerText();
        assert.ok(text.toUpperCase().includes(name.toUpperCase()) && text.includes(number));
        assert.match(text, /Eligible.*Directory inclusion is pending.*No direct website visit or readiness assessment/s);
        assert.equal(await filings.getByRole("link").getAttribute("href"), "registers.html#filing-commodity-trading-" + number);
        assert.equal(await direct.count(), 0);
        assert.match(await status.innerText(), /Reviewed filings: 1/);
        if (compare) {
          assert.match(await status.innerText(), /no measurement to compare/);
          assert.equal(await page.getByRole("article").count(), 0);
        }
      }
    }
    await input.fill("03769991");
    assert.match(await filings.innerText(), /MERCURIA ENERGY LIMITED.*Excluded/s);
    assert.doesNotMatch(await filings.innerText(), /Eligible|08177676/);
    await input.fill("mErCuRiA");
    assert.equal(await filings.count(), 2);
    for (const number of ["01170825", "00525037"]) {
      await input.fill(number);
      assert.equal(await filings.count(), 0);
      assert.equal(await direct.count(), 1);
      assert.match(await direct.innerText(), compare ? /Unscored website visit/ : /No visit recorded/);
    }
    for (const [filter, query] of [["manufacturing", "08177676"], ["", "8177676"], ["", "No such company"]]) {
      await sector.selectOption(filter);
      await input.fill(query);
      assert.match(await status.innerText(), /No matches.*assessments.*websites.*filings/);
      assert.equal(await filings.count(), 0);
      assert.ok(await page.locator('#search-help a[href="registers.html"]').isVisible());
    }
    await input.fill("08177676");
    await input.fill("   ");
    assert.equal(await filings.count(), 0);
    assert.ok(await page.locator("#search-help").isHidden());
    await sector.selectOption("commodity-trading");
    await input.fill("Mercuria");
    await page.getByRole("button", { name: "Clear filters" }).press("Enter");
    assert.equal(await input.inputValue(), "");
    assert.equal(await sector.inputValue(), "");
    assert.ok(await input.evaluate(node => node === document.activeElement));
    assert.equal(await filings.count(), 0);

    for (const width of [1280, 320]) {
      await page.setViewportSize({ width, height: 720 });
      await page.goto(url);
      await input.fill("08177676");
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
      await filings.getByRole("link").press("Enter");
      await page.waitForURL("**/registers.html#filing-commodity-trading-08177676");
      const target = page.locator("#commodity-trading details[open] .filing:target");
      assert.match(await target.innerText(), /MERCURIA EUROPE TRADING LIMITED.*08177676.*pending.*Markets sponsored access/s);
      assert.match(await target.getByRole("link").getAttribute("href"), /company\/08177676\/filing-history\//);
      assert.ok(await target.evaluate(node => {
        const rect = node.getBoundingClientRect();
        return rect.top >= 0 && rect.bottom <= innerHeight && rect.right <= innerWidth;
      }));
    }
    assert.deepEqual(errors, []);
  });
}

test("compare register and website results offline, restore a selection and remove entries", async t => {
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const page = await browser.newPage({ offline: true, viewport: { width: 320, height: 720 } });
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  page.on("request", request => {
    if (!request.url().startsWith("file:")) errors.push(request.url());
  });
  const url = dir => pathToFileURL(path.resolve(dir, "compare.html")).href;
  await page.goto(url(process.argv[3]));
  assert.match(await page.locator("main").innerText(), /No scans have run yet/);
  assert.equal(await page.getByRole("searchbox").count(), 0);

  await page.goto(url(process.argv[2]));
  const input = page.getByRole("searchbox", { name: /organisation/ });
  const cards = page.getByRole("article");
  assert.ok(await page.locator("#empty").isVisible());
  await input.fill("british");
  const names = await page.locator("#results button span").evaluateAll(spans =>
    spans.map(span => span.firstChild.textContent));
  assert.ok(names.length > 1);
  assert.deepEqual(names, [...names].sort(new Intl.Collator("en-GB", { sensitivity: "base" }).compare));
  await input.fill("no such company");
  assert.match(await page.locator("#matches").innerText(), /No matches/);
  await input.fill("HM Revenue");
  await input.press("Tab");
  await page.keyboard.press("Enter");
  assert.equal(await cards.count(), 1);
  assert.match(await cards.first().innerText(), /Readiness assessment.*HM Revenue & Customs.*No level · Unknown/s);
  assert.equal(await cards.first().getByRole("link").getAttribute("href"), "org/hm-revenue-customs.html");
  assert.ok(await input.evaluate(node => node === document.activeElement));

  const subsidiary = page.getByRole("search").getByRole("button", { name: /British Telecommunications Limited/ });
  for (const query of ["British Telecom", "01800000", "bT"]) {
    await input.fill(query);
    assert.ok(await subsidiary.isVisible());
  }
  await subsidiary.click();
  assert.equal(await cards.count(), 2);
  assert.match(await cards.last().innerText(), /Unscored.*No visit recorded for this run.*No readiness score/s);
  assert.doesNotMatch(await cards.last().innerText(), /level|Hybrid key exchange/i);
  await input.fill("01800000");
  assert.ok(await subsidiary.isDisabled());
  await input.fill("Leeds City Council");
  await page.getByRole("button", { name: /Add.*Leeds City Council/ }).click();
  assert.ok(await input.isDisabled());
  assert.equal(await cards.count(), 3);
  const history = page.locator("#runs li");
  assert.equal(await history.count(), 1);
  assert.equal(await history.first().getByRole("link").getAttribute("href"), "data/runs/2026-12-01T030000Z.json");
  assert.deepEqual(await history.locator("dd").allTextContents(),
    ["No level · Unknown", "No visit recorded for this run", "No visit recorded for this run"]);
  const link = await page.getByRole("link", { name: "Link to this selection" }).getAttribute("href");
  assert.equal(link, page.url());
  assert.deepEqual(new URLSearchParams(new URL(link).hash.slice(1)).getAll("org"),
    ["hm-revenue-customs", "visit:01800000", "visit:planning:195"]);
  await page.reload();
  assert.deepEqual(await cards.getByRole("heading").allTextContents(),
    ["HM Revenue & Customs", "British Telecommunications Limited", "Leeds City Council"]);
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
  await page.setViewportSize({ width: 1280, height: 900 });
  const positions = await cards.evaluateAll(nodes => nodes.map(node => node.getBoundingClientRect().top));
  assert.equal(new Set(positions).size, 1);

  await page.getByRole("button", { name: "Remove British Telecommunications Limited" }).click();
  assert.equal(await cards.count(), 2);
  assert.doesNotMatch(page.url(), /01800000/);
  await page.goto(link + "&org=hm-revenue-customs&org=missing");
  await page.locator("#status").filter({ hasText: "unavailable" }).waitFor();
  assert.equal(await cards.count(), 3);
  assert.equal(await page.locator("#share").getAttribute("href"), link);
  for (let i = 3; i > 0; i--) await cards.first().getByRole("button").click();
  assert.ok(await page.locator("#empty").isVisible());
  assert.equal(page.url(), url(process.argv[2]));
  assert.deepEqual(errors, []);
});
