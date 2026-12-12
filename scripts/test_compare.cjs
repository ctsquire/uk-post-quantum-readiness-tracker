const assert = require("node:assert/strict");
const path = require("node:path");
const { test } = require("node:test");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright-core");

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
