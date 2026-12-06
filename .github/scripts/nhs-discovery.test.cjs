const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { test } = require('node:test');
const { assign, queue } = require('./nhs-discovery-issues.cjs');
const { checkRegister, loadDecisions, prepare } = require('../../scripts/nhs-discovery.cjs');
const candidates = require('../../internal/nhsimport/testdata/discovery-new.json');

const repo = { owner: 'example', repo: 'tracker' };
const report = { new: candidates };
const [ambiguous, verified] = candidates;

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'nhs-discovery-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const register = path.join(dir, 'nhs-trusts.json');
  const decisionsDir = path.join(dir, 'decisions');
  fs.mkdirSync(decisionsDir);
  const existing = {
    id: 'curated', name: 'Curated name after a merger', register: { identifier: 'ODS R0A' },
    endpoints: [{ host: 'group.example.org', role: 'website', shared: true, operator: 'Hospital group',
      operator_source: 'https://group.example.org/trusts', source: 'https://group.example.org/curated' }],
    mail_domains: [], notes: 'Prior evidence review. Keep the former mail domain out.',
  };
  fs.writeFileSync(register, JSON.stringify({ organisations: [existing] }));
  function record(candidate, status, finding, website) {
    const sources = [candidate.register.url, 'https://group.example.org/entities'];
    if (website) sources.push(website.source);
    const decision = { name: candidate.name, date: '2026-12-06', status, finding, sources, website };
    const code = candidate.register.identifier.split(' ')[1];
    fs.writeFileSync(path.join(decisionsDir, code + '.json'), JSON.stringify(decision));
  }
  return { existing, register, decisionsDir, record, load: () => loadDecisions(decisionsDir),
    sector: () => JSON.parse(fs.readFileSync(register)) };
}

function githubFixture() {
  const issues = [];
  const assignments = [];
  const github = {
    paginate: async (method, options) => {
      if (method === github.rest.issues.listEvents) {
        return assignments.includes(options.issue_number) ? [{ event: 'assigned', assignee: { login: 'Copilot' } }] : [];
      }
      assert.equal(method, github.rest.issues.listForRepo);
      assert.equal(options.state, 'all');
      return structuredClone(issues);
    },
    rest: { issues: {
      listForRepo: Symbol('listForRepo'),
      listEvents: Symbol('listEvents'),
      create: async ({ title, body }) => {
        const issue = { number: issues.length + 1, title, body, state: 'open', assignees: [], user: { login: 'github-actions[bot]' } };
        issues.push(issue);
        return { data: issue };
      },
      addAssignees: async ({ issue_number, assignees, agent_assignment }) => {
        assert.deepEqual(assignees, ['copilot-swe-agent[bot]']);
        assert.equal(agent_assignment.target_repo, 'example/tracker');
        assert.equal(agent_assignment.base_branch, 'main');
        const issue = issues.find(i => i.number === issue_number);
        issue.assignees = [{ login: 'Copilot' }];
        assignments.push(issue_number);
        return { data: issue };
      },
    } },
  };
  return { github, issues, assignments };
}

test('issue creation, resumed assignment and decision-only or register PR inputs', async t => {
  const f = fixture(t);
  const { github, issues, assignments } = githubFixture();
  const pending = () => queue(github, repo, report, f.load());

  assert.deepEqual(await pending(), [1, 2]);
  assert.match(issues[0].body, /ODS record RA7/);
  assert.match(issues[0].body, /data\/nhs-discovery\/RA7.json/);
  // Retry after an interruption between issue creation and assignment.
  await assign(github, repo, 'main', await pending());
  issues[0].assignees = []; // original agent PR can still be awaiting review
  await assign(github, repo, 'main', await pending());
  assert.deepEqual(assignments, [1, 2]); // one agent PR task per code
  assert.equal(issues.length, 2);

  // Synthetic agent findings. Only the group could be identified for RA7.
  f.record(ambiguous, 'unresolved', 'The group directory lists multiple trusts but attributes no service to this one.');
  f.record(verified, 'verified', 'ODS and the official legal notice identify the trust and its public website.',
    { host: 'valley.example.org', source: 'https://valley.example.org/legal' });
  const decisions = f.load();
  const before = fs.readFileSync(f.register, 'utf8');
  assert.equal(prepare(report, 'RA7', decisions, f.register), false);
  assert.equal(fs.readFileSync(f.register, 'utf8'), before);
  assert.equal(prepare(report, 'T01', decisions, f.register), true);
  const after = fs.readFileSync(f.register, 'utf8');
  assert.equal(prepare(report, 'T01', decisions, f.register), false);
  assert.equal(fs.readFileSync(f.register, 'utf8'), after);
  assert.deepEqual(f.sector().organisations, [f.existing, {
    ...verified, endpoints: [{ host: 'valley.example.org', source: 'https://valley.example.org/legal', role: 'website' }],
  }]);
  checkRegister(decisions, f.sector());
  assert.deepEqual(await pending(), []);
  assert.throws(() => checkRegister(decisions, { organisations: [...f.sector().organisations, ambiguous] }));
});

test('a previous exclusion survives a rename; a closed review stays closed', async t => {
  const f = fixture(t);
  f.record({ ...verified, name: 'Previous legal name' }, 'excluded', 'The prior correction removed the entire trust.');
  const { github, issues } = githubFixture();
  issues.push({ state: 'closed', user: { login: 'github-actions[bot]' }, body: '<!-- pqtracker:nhs-discovery:RA7 -->' });
  assert.deepEqual(await queue(github, repo, report, f.load()), []);
  assert.equal(issues.length, 1);
  assert.equal(prepare(report, 'T01', f.load(), f.register), false);
  checkRegister(f.load(), f.sector());
  assert.deepEqual(f.sector().organisations, [f.existing]);
});

test('invalid imports and stale or contradictory decisions cannot create additions', async t => {
  const f = fixture(t);
  const { github, issues } = githubFixture();
  f.record(verified, 'verified', 'Official legal notice identifies the trust.',
    { host: 'valley.example.org', source: 'https://valley.example.org/legal' });
  const decisions = f.load();
  const invalid = { new: [...candidates, { ...verified, register: { identifier: 'bad' } }] };
  await assert.rejects(queue(github, repo, invalid, decisions));
  assert.equal(issues.length, 0);
  const before = fs.readFileSync(f.register, 'utf8');
  for (const changed of [invalid, { new: [] }, { new: [{ ...verified, name: 'Changed legal name' }] }]) {
    assert.throws(() => prepare(changed, 'T01', decisions, f.register));
  }
  f.record(ambiguous, 'unresolved', 'Group only.', { host: 'group.example.org', source: 'https://group.example.org' });
  assert.throws(f.load, /Only a verified decision/);
  assert.equal(fs.readFileSync(f.register, 'utf8'), before);
});
