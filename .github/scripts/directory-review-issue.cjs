const { createHash } = require('node:crypto');
const { managedIssues } = require('./review-issues.cjs');
const { evidence } = require('../../scripts/directory-review.cjs');
const directory = require('../../internal/dashboard/directory.json');

// Only link to fixed register URLs. Keep names and statuses inside a single
// inline code span, even if a published name contains Markdown or a mention.
function plain(value) {
  if (typeof value !== 'string' || !value.trim() || value.length > 250 || /[\p{Cc}\p{Cf}]/u.test(value)) {
    throw new Error('Invalid report text');
  }
  return '`' + value.replaceAll('`', "'").replaceAll('@', '＠').replaceAll('<', '‹').replaceAll('>', '›') + '`';
}

function lines(rows, candidates) {
  const label = row => `[${row.id}](${evidence(row.id)}) · ${plain(row.name)}`;
  const findings = [];
  for (const row of rows) {
    if (row.result === 'changed') {
      findings.push(`- ${label(row)} · Register shows ${plain(row.published_name)} · ${plain(row.status)}`);
    } else if (row.result === 'missing') {
      findings.push(`- ${label(row)} · Record missing. Check the register before drawing conclusions.`);
    } else if (row.result !== 'matched') {
      throw new Error('Unexpected review result');
    }
  }
  if (candidates.length) {
    findings.push('', '### Active metropolitan district councils outside the sample', '',
      ...candidates.map(row => `- ${label(row)}`));
  }
  return findings;
}

async function maintain(github, repo, issues, source, findings, report, run) {
  const start = `<!-- pqtracker:directory:${source}:start -->`;
  const end = `<!-- pqtracker:directory:${source}:end -->`;
  const matches = issues.filter(item => item.body?.includes(start) || item.body?.includes(end));
  if (matches.length > 1) throw new Error('Multiple directory review issues for the same source');
  const [issue] = matches;
  const hash = createHash('sha256').update(findings.join('\n')).digest('hex');
  const status = `<!-- pqtracker:directory:findings:${hash} -->`;
  const active = findings.length > 0;
  const block = [
    start, status, '',
    `Compared on ${plain(report.checked_on)} · [Workflow run and evidence](${run})`, '',
    ...(active ? findings : ['No outstanding differences or candidates.']), '',
    'Check identity, eligibility, group and website evidence before proposing any edits. Record decisions in the discussion.',
    '', end,
  ].join('\n');
  if (!issue) {
    if (active) await github.rest.issues.create({ ...repo, title: `Monthly directory review · ${source}`, body: block });
    return;
  }
  const before = issue.body.indexOf(start);
  const after = issue.body.indexOf(end);
  if (before < 0 || after <= before || before !== issue.body.lastIndexOf(start) || after !== issue.body.lastIndexOf(end)) {
    throw new Error('Malformed directory review issue');
  }
  // Repeated findings leave even a manually closed issue untouched.
  if (issue.body.slice(before, after).includes(status)) return;
  const body = issue.body.slice(0, before) + block + issue.body.slice(after + end.length);
  const update = { ...repo, issue_number: issue.number, body };
  if (active && issue.state === 'closed') update.state = 'open';
  if (!active && issue.state === 'open') Object.assign(update, { state: 'closed', state_reason: 'completed' });
  await github.rest.issues.update(update);
}

module.exports = async function sync(github, repo, report, run, entries = directory) {
  if (!/^https:\/\/github\.com\/[\w.-]+\/[\w.-]+\/actions\/runs\/\d+\/attempts\/\d+$/.test(run)
    || !Array.isArray(report.tracked) || !Array.isArray(report.candidates)
    || report.tracked.length !== entries.length) throw new Error('Invalid directory report');
  const ids = new Set();
  for (const [index, row] of report.tracked.entries()) {
    const entry = entries[index];
    if (row.id !== (entry.number ?? entry.planningID) || row.name !== entry.name || ids.has(row.id)) {
      throw new Error('Directory report does not match the approved entries');
    }
    ids.add(row.id);
  }
  for (const row of report.candidates) {
    if (typeof row.id !== 'number' || ids.has(row.id)) throw new Error('Invalid council candidate');
    ids.add(row.id);
  }
  const issues = await managedIssues(github, repo);
  for (const source of ['Companies House', 'Planning Data']) {
    const planning = source === 'Planning Data';
    const rows = report.tracked.filter(row => (typeof row.id === 'number') === planning);
    // A partial comparison must never erase or resolve the last complete review.
    if (!rows.length || rows.some(row => row.result === 'unavailable')) continue;
    const findings = lines(rows, planning ? report.candidates : []);
    await maintain(github, repo, issues, source, findings, report, run);
  }
};
