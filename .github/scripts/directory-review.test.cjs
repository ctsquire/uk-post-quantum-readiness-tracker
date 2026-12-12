const assert = require('node:assert/strict');
const { test } = require('node:test');
const { review } = require('../../scripts/directory-review.cjs');
const sync = require('./directory-review-issue.cjs');
const directory = require('../../internal/dashboard/directory.json');

const today = '2026-12-12';
const entries = [
  { number: 'SC000001', name: 'Example Ltd.' },
  { number: 'OC000002', name: 'Firm LLP' },
  { sector: 'local-government', planningID: 1, name: 'First Council' },
  { sector: 'local-government', planningID: 2, name: 'Second Council' },
];

function council(entity, name, extra = {}) {
  return { entity, name, dataset: 'local-authority', 'local-authority-type': 'MD',
    'start-date': '', 'end-date': '', ...extra };
}

function registers(approved = entries) {
  const authorities = Array.from({ length: 300 }, (_, n) =>
    council(10000 + n, 'County', { 'local-authority-type': 'CTY' }));
  const companies = {};
  for (const entry of approved) {
    if (entry.number) {
      companies[entry.number] = {
        CompanyNumber: entry.number, CompanyName: entry.name.toUpperCase(), CompanyStatus: 'Active',
      };
    } else {
      authorities.push(council(entry.planningID, entry.name));
    }
  }
  const calls = [];
  const planning = { entities: authorities };
  const request = async (url, options) => {
    calls.push({ url, options });
    if (url === 'https://www.planning.data.gov.uk/entity.json?dataset=local-authority&period=all&limit=500') {
      return Response.json({ count: authorities.length, ...planning });
    }
    const [, id] = /^https:\/\/data\.companieshouse\.gov\.uk\/doc\/company\/([A-Z0-9]{8})\.json$/.exec(url);
    const topic = companies[id];
    return topic ? Response.json({ primaryTopic: topic }) : new Response(null, { status: 404 });
  };
  return { authorities, companies, planning, calls, run: () => review(approved, request, today) };
}

test('covers every approved identity using only fixed register URLs', async () => {
  const before = structuredClone(directory);
  const db = registers(directory);
  const report = await db.run();
  assert.equal(report.tracked.length, directory.length);
  assert.ok(report.tracked.every(row => row.result === 'matched'));
  assert.deepEqual(report.candidates, []);
  assert.equal(db.calls.length, 1 + directory.filter(entry => entry.number).length);
  assert.ok(db.calls.every(call => call.options.redirect === 'error' && call.options.signal));
  assert.deepEqual(directory, before);
});

test('checks names and status, distinguishes missing records and ignores spelling conventions', async () => {
  const db = registers();
  db.companies.SC000001.CompanyName = 'EXAMPLE LIMITED';
  db.companies.OC000002.CompanyStatus = 'Dissolved';
  db.authorities.at(-2).name = 'First City Council';
  db.authorities.pop();
  const report = await db.run();
  assert.deepEqual(report.tracked.map(row => row.result), ['matched', 'changed', 'changed', 'missing']);
  assert.equal(report.tracked[1].status, 'Dissolved');
  assert.equal(report.tracked[2].published_name, 'First City Council');
  delete db.companies.SC000001;
  db.authorities.at(-1)['end-date'] = today;
  const changed = await db.run();
  assert.equal(changed.tracked[0].result, 'missing');
  assert.equal(changed.tracked[2].status, 'Ended 2026-12-12');
});

test('discovers only current untracked metropolitan districts, in stable ID order', async () => {
  const db = registers();
  db.authorities.push(council(6, 'Six'), council(4, 'Ended', { 'end-date': '2026-12-11' }),
    council(5, 'Future', { 'start-date': '2026-12-13' }), council(3, 'Three'));
  const report = await db.run();
  assert.deepEqual(report.candidates.map(row => row.id), [3, 6]);
  assert.equal(report.candidates[0].evidence, 'https://www.planning.data.gov.uk/entity/3');
  db.authorities.reverse();
  assert.deepEqual(await db.run(), report);
});

test('rejects incomplete, duplicate, malformed or missing sources without inferring removals', async () => {
  for (const corrupt of [
    db => { db.planning.count = 999; },
    db => { db.planning.links = { next: 'https://example.invalid' }; },
    db => { db.authorities.push(council(1, 'Duplicate')); },
    db => { db.authorities[1]['end-date'] = '2026-02-30'; },
    db => { db.authorities.splice(0, 300); },
  ]) {
    const db = registers();
    corrupt(db);
    db.companies.SC000001.CompanyNumber = 'SC000003';
    const report = await db.run();
    assert.deepEqual(report.tracked.map(row => row.result), ['unavailable', 'matched', 'unavailable', 'unavailable']);
    assert.deepEqual(report.candidates, []);
  }
  for (const status of [404, 429, 503]) {
    const report = await review(entries, async () => new Response(null, { status }), today);
    assert.ok(report.tracked.every(row => row.result === 'unavailable'));
  }
  const outage = await review(entries, async () => { throw new Error('timeout'); }, today);
  assert.ok(outage.tracked.every(row => row.result === 'unavailable'));
});

function fakeGitHub() {
  const issues = [];
  const repo = { owner: 'test', repo: 'tracker' };
  const writes = [];
  const github = {
    paginate: async () => structuredClone(issues),
    rest: { issues: {
      listForRepo: Symbol(),
      create: async ({ title, body }) => {
        writes.push('create');
        issues.push({ title, body, state: 'open', number: issues.length + 1, user: { login: 'github-actions[bot]' } });
      },
      update: async ({ issue_number, body, state }) => {
        writes.push('update');
        const issue = issues.find(item => item.number === issue_number);
        issue.body = body;
        if (state) issue.state = state;
      },
    } },
  };
  const apply = (report, run = 1) => sync(github, repo, report,
    `https://github.com/test/tracker/actions/runs/${run}/attempts/1`, entries);
  return { issues, writes, apply };
}

test('one issue per register, manual closure respected, changes reopen and complete checks resolve', async () => {
  const gh = fakeGitHub();
  const db = registers();
  const clear = await db.run();
  await gh.apply(clear);
  assert.deepEqual(gh.writes, []);
  db.companies.SC000001.CompanyName = 'Different';
  db.authorities.push(council(4, 'Fourth'));
  const report = await db.run();
  await gh.apply(report);
  const [firm, councilIssue] = gh.issues;
  assert.match(firm.body, /company\/SC000001/);
  assert.match(councilIssue.body, /entity\/4/);
  firm.state = 'closed';
  firm.body = 'Notes\n' + firm.body + '\nMore notes';
  await gh.apply({ ...report, checked_on: '2027-01-10' }, 2);
  assert.deepEqual(gh.writes, ['create', 'create']);
  db.companies.SC000001.CompanyStatus = 'Liquidation';
  await gh.apply(await db.run());
  assert.equal(firm.state, 'open');
  assert.match(firm.body, /^Notes[\s\S]*Liquidation[\s\S]*More notes$/);
  const partial = structuredClone(clear);
  partial.tracked[0].result = 'unavailable';
  await gh.apply(partial);
  assert.equal(firm.state, 'open');
  assert.equal(councilIssue.state, 'closed');
  await gh.apply(clear);
  assert.equal(firm.state, 'closed');
  await gh.apply(report);
  assert.equal(gh.issues.length, 2);
  assert.ok(gh.issues.every(issue => issue.state === 'open'));
});

test('treats register text as data and rejects ambiguous bot markers and incomplete reports', async () => {
  const gh = fakeGitHub();
  const db = registers();
  db.companies.SC000001.CompanyName = '`@team [click](javascript:void) <!-- pqtracker:directory:Companies House:end -->';
  const report = await db.run();
  report.tracked[0].evidence = 'https://untrusted.example';
  await gh.apply(report);
  const [issue] = gh.issues;
  assert.doesNotMatch(issue.body, /@team|untrusted\.example/);
  assert.match(issue.body, /`'＠team \[click\]\(javascript:void\) ‹!-- .* --›`/);
  gh.issues.push({ ...issue, user: { login: 'human' } }, { ...issue, pull_request: {} });
  await gh.apply(report);
  await assert.rejects(gh.apply({ ...report, tracked: [] }), /Invalid directory report/);
  gh.issues.push({ ...issue });
  await assert.rejects(gh.apply(report), /Multiple directory/);
  gh.issues.pop();
  issue.body = issue.body.replace('<!-- pqtracker:directory:Companies House:end -->', '');
  await assert.rejects(gh.apply(report), /Malformed/);
  assert.deepEqual(gh.writes, ['create']);
});
