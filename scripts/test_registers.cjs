const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const {test} = require("node:test");
const {pathToFileURL} = require("node:url");
const {chromium} = require("playwright-core");

test("sector register links, methods and mobile layout", async t => {
  const browser = await chromium.launch({channel:"chrome"});
  t.after(() => browser.close());
  const page = await browser.newPage({ offline:true, viewport:{width:320,height:720} });
  await page.goto(pathToFileURL(path.resolve(process.argv[2],"sector/energy-utilities.html")).href);
  await page.locator('a[href="../registers.html#energy-utilities"]').click();
  await page.waitForURL("**/registers.html#energy-utilities");
  assert.equal(await page.locator("section").count(),15);
  const daily=JSON.parse(fs.readFileSync(path.resolve(process.argv[2],"data/daily.json"),"utf8"));
  assert.equal(await page.locator("#daily a").getAttribute("href"),"data/daily.json");
  assert.equal(await page.locator(".daily").count(),15);
  assert.equal(await page.locator('a[download]').getAttribute('href'),"data/registers.json");
  const report=JSON.parse(fs.readFileSync(path.resolve(process.argv[2],"data/registers.json"),"utf8"));
  for(const section of await page.locator("section").all()){
    for(const summary of await section.locator("summary").all()){
      await summary.focus();
      await page.keyboard.press("Enter");
    }
    assert.equal(await section.locator("details:not([open])").count(),0);
    const id=await section.getAttribute("id");
    const matches=daily.sectors[id];
    const evidence=await section.locator(".daily").innerText();
    assert.ok(evidence.includes(matches.members.toLocaleString("en-GB")+" approved memberships"));
    assert.ok(evidence.includes(matches.visits.toLocaleString("en-GB")+" recorded visits"));
    const counts=report.registers.find(r=>r.sector===id).counts;
    const expected=["candidates","included","pending","excluded","unresolved"].map(k=>String(counts[k]));
    assert.deepEqual(await section.locator("dd").allTextContents(), expected);
  }
  await page.addStyleTag({content:"body { font-family:monospace; font-size:20px }"});
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
});
