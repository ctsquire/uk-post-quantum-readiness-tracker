const assert = require("node:assert/strict");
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
