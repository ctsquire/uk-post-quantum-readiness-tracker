// Exercise the same JavaScript visitors receive, with a fixed clock and one built page.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const site = process.argv[2];
const html = fs.readFileSync(path.join(site, "index.html"), "utf8");
const latest = JSON.parse(fs.readFileSync(path.join(site, "data/latest.json"), "utf8"));
const perRun = JSON.parse(fs.readFileSync(path.join(site, "data/runs", latest.run_id + ".json"), "utf8"));
const stamp = html.match(/<time id="scan-finished" datetime="([^"]+)"/)[1];
assert.equal(latest.finished_at, "2026-12-01T03:00:01Z");
assert.equal(Date.parse(stamp), Date.parse(latest.finished_at));
assert.equal(perRun.finished_at, latest.finished_at);
assert.equal(perRun.run_id, latest.run_id);
assert.ok(html.includes('<script src="freshness.js" defer></script>'));
assert.ok(html.includes(`href="data/runs/${latest.run_id}.json"`));

const javascript = fs.readFileSync(path.join(site, "freshness.js"), "utf8");
const finished = Date.parse(stamp);
const deadline = finished + 48 * 60 * 60 * 1000;
const notice = { hidden: true, textContent: "" };
let update;
let now = deadline - 1;
const sandbox = {
  Date: { now: () => now, parse: Date.parse },
  document: {
    getElementById: (id) => id === "scan-finished" ? { dateTime: stamp } : notice,
    addEventListener: () => {},
  },
  window: { addEventListener: () => {}, setInterval: (fn) => { update = fn; } },
};
vm.runInNewContext(javascript, sandbox);
assert.equal(notice.hidden, true);
now = deadline;
update();
assert.equal(notice.hidden, false);
assert.match(notice.textContent, /published data is stale/);
vm.runInNewContext(javascript, sandbox);
assert.equal(notice.hidden, false);
now = finished - 1;
update();
assert.match(notice.textContent, /could not be verified/);
