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
    if(id==="commodity-trading"){
      assert.ok(evidence.includes(matches.members+" eligible companies"));
      assert.ok(evidence.includes(matches.visits+" with a matching visit"));
    }else{
      assert.ok(evidence.includes(matches.members.toLocaleString("en-GB")+" approved memberships"));
      assert.ok(evidence.includes(matches.visits.toLocaleString("en-GB")+" recorded visits"));
    }
    const counts=report.registers.find(r=>r.sector===id).counts;
    const expected=["candidates","included","pending","excluded","unresolved"].map(k=>String(counts[k]));
    assert.deepEqual(await section.locator("dd").allTextContents(), expected);
  }
  await page.addStyleTag({content:"body { font-family:monospace; font-size:20px }"});
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);
});

test("reconcile the national sample with distinct register visits", async t => {
  const site = path.resolve(process.argv[2]);
  const read = name => JSON.parse(fs.readFileSync(path.join(site, "data", name + ".json"), "utf8"));
  const daily = read("daily");
  const national = read("index").runs.at(-1);
  const recorded = read("directory").entries.filter(e => e.history.at(-1).status !== "missing");
  const matches = new Set(Object.values(daily.sectors).flatMap(s =>
    s.links.filter(l => l.visit_id && l.visit_status !== "missing").map(l => l.visit_id)));
  assert.equal(daily.run_id, national.run_id);
  assert.equal(daily.recorded_visits, national.visits);
  assert.equal(daily.inconclusive_visits, national.inconclusive);
  assert.equal(daily.distinct_visits, matches.size);
  assert.deepEqual(daily.unmatched_visits, recorded.map(e => e.id).filter(id => !matches.has(id)).sort());
  const browser = await chromium.launch({channel:"chrome"});
  t.after(() => browser.close());
  for (const width of [320, 1280]) {
    const page = await browser.newPage({offline:true, viewport:{width, height:800}});
    await page.goto(pathToFileURL(path.join(site, "index.html")).href);
    await page.locator("#companies summary").press("Enter");
    const directory = await page.locator("#directory").innerText();
    assert.match(directory, /Recorded visits count towards national website coverage/);
    assert.doesNotMatch(directory, /do not count towards the charts or coverage totals/);
    await page.locator('#overview a[href="registers.html#daily"]').click();
    await page.waitForURL("**/registers.html#daily");
    const text = await page.locator("#daily").innerText();
    assert.ok(text.includes(national.date));
    assert.ok(text.includes(national.visits.toLocaleString("en-GB")+" recorded website visits nationwide"));
    assert.ok(text.includes(matches.size.toLocaleString("en-GB")+" match at least one"));
    for (const id of daily.unmatched_visits) assert.ok(text.includes(id));
    assert.match(text, /Inconclusive attempts count as visits. Missing visits do not/);
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth));
    await page.close();
  }
});
