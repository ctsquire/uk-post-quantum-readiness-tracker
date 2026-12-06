const assert = require('node:assert/strict');
const { test } = require('node:test');
const sync = require('./bank-review-issue.cjs');

const repo = { owner: 'example', repo: 'tracker' };
const run = 'https://github.com/example/tracker/actions/runs/100/attempts/1';
const laterRun = 'https://github.com/example/tracker/actions/runs/101/attempts/1';

function report(active = true) {
  const notice = {
    title: 'Example transfer',
    frns: ['123456', '234567'],
    review_on: '2027-01-01',
    review_state: active ? 'review_due' : 'scheduled',
    issue: 'https://github.com/example/tracker/issues/12',
    sources: ['https://example.com/customer-notice'],
  };
  return {
    checked_on: '2027-01-08',
    banks: { url: 'https://www.bankofengland.co.uk/banks.csv', as_of: '2026-12-31' },
    building_societies: { url: 'https://www.bankofengland.co.uk/societies.csv', as_of: '2026-12-31' },
    fca_register: 'https://register.fca.org.uk/',
    tracked_frns_absent_from_uk_lists: active ? [{ frn: '123456', name: 'Example Bank' }] : [],
    tracked_name_differences: active ? [{ frn: '234567', name: 'Tracker Name', pra_name: 'PRA Name' }] : [],
    untracked_building_societies: active ? [{ frn: '345678', name: 'Example Building Society' }] : [],
    transfer_and_ownership_watch: [notice, { ...notice, title: 'Future transfer', review_state: 'scheduled' }],
  };
}

function fakeGitHub() {
  const issues = [];
  const writes = [];
  const api = {
    listForRepo: Symbol('listForRepo'),
    create: async ({ title, body }) => {
      issues.push({ number: 7, title, body, state: 'open', user: { login: 'github-actions[bot]' } });
      writes.push('create');
    },
    update: async ({ issue_number, ...params }) => {
      const issue = issues.find(item => item.number === issue_number);
      for (const field of ['state', 'state_reason', 'body']) {
        if (Object.hasOwn(params, field)) issue[field] = params[field];
      }
      writes.push('update');
    },
  };
  const github = {
    rest: { issues: api },
    paginate: async (method, params) => {
      assert.equal(method, api.listForRepo);
      assert.deepEqual(params, { ...repo, state: 'all', per_page: 100 });
      return structuredClone(issues);
    },
  };
  return { issues, writes, sync: (data, url = run) => sync(github, repo, data, url) };
}

test('clear, create, repeat, close and reopen the same issue', async () => {
  const gh = fakeGitHub();
  await gh.sync(report(false));
  assert.deepEqual(gh.writes, []);

  await gh.sync(report());
  const [issue] = gh.issues;
  for (const evidence of ['Example Bank', 'Tracker Name', 'PRA Name', 'Example Building Society', 'Example transfer',
    'FRN 123456', 'FRNs 123456, 234567', '2026-12-31', '2027-01-01', 'banks.csv', 'societies.csv',
    'register.fca.org.uk', '/issues/12', 'customer-notice', run]) {
    assert.ok(issue.body.includes(evidence), evidence);
  }
  assert.ok(!issue.body.includes('Future transfer'));
  issue.body = `Maintainer notes above\r\n${issue.body}\r\nNotes below`;
  issue.comments = ['Checked the PRA evidence'];
  issue.title = 'Maintainer title';

  await gh.sync(report());
  assert.deepEqual(gh.writes, ['create']);
  await gh.sync(report(), laterRun);
  assert.ok(issue.body.includes(laterRun));
  assert.equal(issue.state, 'open');
  await gh.sync(report(false), laterRun);
  assert.equal(issue.state, 'closed');
  assert.equal(issue.state_reason, 'completed');
  assert.match(issue.body, /no discrepancies or due notices/);
  await gh.sync(report(false));
  await gh.sync(report());
  assert.equal(issue.state, 'open');
  assert.equal(gh.issues.length, 1);
  assert.deepEqual(gh.writes, ['create', 'update', 'update', 'update']);
  assert.ok(issue.body.startsWith('Maintainer notes above\r\n'));
  assert.ok(issue.body.endsWith('\r\nNotes below'));
  assert.deepEqual(issue.comments, ['Checked the PRA evidence']);
  assert.equal(issue.title, 'Maintainer title');
});

test('honour manual closure until findings change or recur after a clear report', async () => {
  const gh = fakeGitHub();
  await gh.sync(report());
  const [issue] = gh.issues;
  issue.state = 'closed';
  await gh.sync({ ...report(), checked_on: '2027-02-08' }, laterRun);
  assert.equal(issue.state, 'closed');
  assert.deepEqual(gh.writes, ['create']);

  const changed = report();
  changed.tracked_name_differences[0].pra_name = 'Updated PRA Name';
  await gh.sync(changed, laterRun);
  assert.equal(issue.state, 'open');
  issue.state = 'closed';
  await gh.sync(report(false));
  assert.equal(issue.state, 'closed');
  assert.match(issue.body, /no discrepancies or due notices/);
  await gh.sync(changed);
  assert.equal(issue.state, 'open');
});

test('a due transfer creates an alert even when the register comparison is clear', async () => {
  const gh = fakeGitHub();
  const data = report(false);
  data.transfer_and_ownership_watch[0].review_state = 'review_due';
  await gh.sync(data);
  assert.deepEqual(gh.writes, ['create']);
  assert.match(gh.issues[0].body, /Example transfer/);
});

test('missing or incomplete comparisons leave the previous alert intact', async () => {
  const gh = fakeGitHub();
  await gh.sync(report());
  const before = structuredClone(gh.issues);
  await assert.rejects(gh.sync(undefined));
  await assert.rejects(gh.sync({ ...report(false), banks: { url: report().banks.url } }));
  await assert.rejects(gh.sync({ ...report(false), untracked_building_societies: '' }));
  assert.deepEqual(gh.issues, before);
  assert.deepEqual(gh.writes, ['create']);
});

test('ignore human issues and pull requests and fail on ambiguous bot issues', async () => {
  const gh = fakeGitHub();
  await gh.sync(report());
  const [issue] = gh.issues;
  gh.issues.unshift({ ...issue, number: 8, user: { login: 'maintainer' } },
    { ...issue, number: 9, pull_request: {} });
  await gh.sync(report(), laterRun);
  assert.ok(issue.body.includes(laterRun));
  gh.issues.push({ ...issue, number: 10 });
  await assert.rejects(gh.sync(report(false)), /Multiple bank register review issues/);
  gh.issues.pop();
  issue.body = issue.body.replace('<!-- pqtracker:bank-review:end -->', '');
  await assert.rejects(gh.sync(report(false)), /Malformed managed section/);
  assert.deepEqual(gh.writes, ['create', 'update']);
});
