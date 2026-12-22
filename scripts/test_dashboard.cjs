const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const { test } = require("node:test");
const { pathToFileURL } = require("node:url");
const { chromium } = require("playwright-core");

test("analytics only runs on the published tracker and respects privacy signals", async t => {
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const dashboard = fs.readFileSync(path.join(process.argv[2], "dashboard.js"), "utf8");
  const origin = "https://ctsquire.github.io";
  const base = "/uk-post-quantum-readiness-tracker/";
  for (const [url, signal, expected] of [
    [origin + base, "", 1], [origin + base + "sector/report.html", "", 1],
    [origin + "/other/", "", 0], ["https://example.org" + base, "", 0],
    [origin + base, "globalPrivacyControl", 0], [origin + base, "doNotTrack", 0]
  ]) {
    const p = await browser.newPage();
    await p.addInitScript(key => {
      Object.defineProperty(navigator, "globalPrivacyControl", {value:key === "globalPrivacyControl"});
      Object.defineProperty(navigator, "doNotTrack", {value:key === "doNotTrack" ? "1" : "0"});
    }, signal);
    let calls = 0;
    await p.route("**/*", route => {
      const target = route.request().url();
      if (target === url) return route.fulfill({path:path.join(process.argv[2], "index.html"), contentType:"text/html"});
      if (target.endsWith("/dashboard.js")) return route.fulfill({body:dashboard, contentType:"application/javascript"});
      if (target === "https://static.cloudflareinsights.com/beacon.min.js") calls++;
      return route.fulfill({body:"", contentType:"application/javascript"});
    });
    await p.goto(url);
    assert.equal(calls, expected, url + signal);
    assert.equal(await p.locator("script[data-cf-beacon]").count(), expected);
    await p.close();
  }
});

test("overview navigation, quick search, trends and downloads work offline", async t => {
  const site = path.resolve(process.argv[2]);
  const { runs } = JSON.parse(fs.readFileSync(path.join(site, "data/index.json"), "utf8"));
  const browser = await chromium.launch({ channel: "chrome" });
  t.after(() => browser.close());
  const page = await browser.newPage({ offline: true, colorScheme: "light", viewport: { width: 360, height: 800 } });
  const errors = [];
  page.on("pageerror", error => errors.push(error.message));
  const home = pathToFileURL(path.join(site, "index.html")).href;
  await page.goto(home);
  const menu = page.locator("#q-burger");
  await menu.click();
  assert.equal(await menu.getAttribute("aria-expanded"), "true");
  assert.ok(await page.locator("#q-close:focus").isVisible());
  await page.keyboard.press("Escape");
  assert.equal(await menu.getAttribute("aria-expanded"), "false");
  assert.ok(await page.locator("#q-burger:focus").isVisible());

  const theme = page.locator("#q-theme");
  const background = () => page.locator("body").evaluate(el => getComputedStyle(el).backgroundColor);
  const light = await background();
  await theme.click();
  assert.equal(await page.locator("html").getAttribute("data-theme"), "dark");
  assert.notEqual(await background(), light);

  const row = page.locator("#measurements tbody[data-name]").first();
  const expected = await row.locator("th a").first().evaluate(a => a.href);
  const search = page.locator("#quick-search");
  await search.fill(await row.getAttribute("data-name"));
  await search.press("ArrowDown");
  assert.equal(await page.locator('#quick-results [aria-selected="true"]').evaluate(a => a.href), expected);
  await search.press("Enter");
  await page.waitForURL(expected);
  assert.ok(await page.locator("main h1").isVisible());

  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(home);
  assert.ok(await page.locator('#q-side [aria-current="page"]').isVisible());
  const latest = runs.at(-1);
  assert.deepEqual(await page.locator(".q-kpis .q-number").allTextContents(), [
    latest.organisations.toLocaleString("en-GB"), latest.level_2_or_higher.toLocaleString("en-GB"),
    latest.visits_collected ? latest.visits.toLocaleString("en-GB") : "—",
  ]);
  await page.locator("#trend-range").selectOption("7");
  const plot = page.locator("#trend-lines .q-plot");
  assert.equal(await plot.getAttribute("role"), runs.length === 1 ? "img" : "slider");
  await plot.press("End");
  const tip = plot.locator(".q-tip");
  assert.ok(await tip.isVisible());
  const text = await tip.innerText();
  assert.ok(text.includes(latest.date));
  assert.ok(text.includes(latest.level_2_or_higher + " at level 2 or higher"));
  assert.ok(text.includes(latest.unknown - latest.not_scanned + " with no level assigned"));
  await plot.press("Escape");
  assert.ok(await tip.isHidden());

  const downloads = page.locator(".q-export");
  await downloads.locator("summary").press("Enter");
  for (const file of ["latest.csv", "paired-coverage.csv", "research.csv", "index.json", "directory.json"]) {
    assert.ok(await downloads.locator(`a[download][href="data/${file}"]`).isVisible(), file);
    assert.ok(fs.statSync(path.join(site, "data", file)).size);
  }
  await page.keyboard.press("Escape");
  assert.ok(await downloads.locator("a[download]").first().isHidden());
  await page.goto(pathToFileURL(path.resolve(process.argv[3], "index.html")).href);
  assert.equal(await page.locator("script[data-cf-beacon]").count(), 0);
  assert.equal(await page.locator('#trend-lines, .q-export a[href="data/latest.csv"]').count(), 0);
  assert.match(await page.locator("main").innerText(), /No scans have run yet/);
  assert.deepEqual(errors, []);
});
