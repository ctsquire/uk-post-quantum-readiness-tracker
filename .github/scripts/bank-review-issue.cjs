const { createHash } = require('node:crypto');

const start = '<!-- pqtracker:bank-review:start -->';
const end = '<!-- pqtracker:bank-review:end -->';
const title = 'Monthly PRA bank register review';

function plain(value) {
  if (typeof value !== 'string' || !value.trim()) throw new Error('Missing review evidence');
  return value.replace(/\s+/g, ' ').trim()
    .replace(/[&<>"'\\`*_~|\[\]()!@:#]/g, char => `&#${char.charCodeAt(0)};`);
}

function link(value, label) {
  const url = new URL(value);
  if (url.protocol !== 'https:' || url.username || url.password) {
    throw new Error('Expected an HTTPS evidence link');
  }
  return `[${label}](<${url.href}>)`;
}

function findings(report) {
  const lines = [];
  const section = (heading, entries, render) => {
    if (!Array.isArray(entries)) throw new Error(`Missing report section: ${heading}`);
    if (entries.length) lines.push(`### ${heading}`, '', ...entries.map(entry => `- ${render(entry)}`), '');
  };
  const firm = entry => `FRN ${plain(entry.frn)} · ${plain(entry.name)}`;

  section('Tracked firms absent from both UK lists', report.tracked_frns_absent_from_uk_lists, firm);
  section('Published name differences', report.tracked_name_differences,
    entry => `${firm(entry)} · PRA name ${plain(entry.pra_name)}`);
  section('Building societies missing from the tracker', report.untracked_building_societies, firm);
  section('Transfer and ownership notices due for review', report.transfer_and_ownership_watch.filter(entry => {
    if (!['review_due', 'scheduled'].includes(entry.review_state)) throw new Error('Unexpected notice state');
    return entry.review_state === 'review_due';
  }), entry => {
    const frns = entry.frns.map(plain).join(', ');
    const sources = entry.sources.map((source, index) => link(source, `Source ${index + 1}`));
    return `${plain(entry.title)} · FRNs ${frns} · due ${plain(entry.review_on)} · ${[
      link(entry.issue, 'Tracking issue'), ...sources,
    ].join(' · ')}`;
  });
  return lines;
}

module.exports = async function sync(github, repo, report, run) {
  const lines = findings(report);
  const active = lines.length > 0;
  const hash = active ? createHash('sha256').update(lines.join('\n')).digest('hex') : 'clear';
  const status = `<!-- pqtracker:bank-review:findings:${hash} -->`;
  const block = [
    start, status, '',
    `Compared on ${plain(report.checked_on)} using the ${link(report.banks.url, 'PRA bank list')} (${plain(report.banks.as_of)}) and ${link(report.building_societies.url, 'PRA building society list')} (${plain(report.building_societies.as_of)}).`,
    `${link(run, 'Workflow run and full report')} · ${link(report.fca_register, 'FCA Financial Services Register')}`,
    '',
    ...(active ? lines : ['The latest comparison found no discrepancies or due notices.', '']),
    'Verify register changes, transfers and the operator of each affected endpoint before proposing data edits. Record evidence and decisions in the issue discussion.',
    '', end,
  ].join('\n');

  const issues = await github.paginate(github.rest.issues.listForRepo, { ...repo, state: 'all', per_page: 100 });
  const matches = issues.filter(issue => !issue.pull_request && issue.user?.login === 'github-actions[bot]'
    && (issue.body?.includes(start) || issue.body?.includes(end)));
  if (matches.length > 1) throw new Error('Multiple bank register review issues have the managed marker');
  const [issue] = matches;
  if (!issue) {
    if (active) await github.rest.issues.create({ ...repo, title, body: block });
    return;
  }

  const before = issue.body.indexOf(start);
  const after = issue.body.indexOf(end);
  if (before < 0 || after <= before || before !== issue.body.lastIndexOf(start) || after !== issue.body.lastIndexOf(end)) {
    throw new Error('Malformed managed section in the bank register review issue');
  }
  const previous = issue.body.slice(before, after);
  const sameFindings = previous.includes(status);
  const body = issue.body.slice(0, before) + block + issue.body.slice(after + end.length);
  const update = { ...repo, issue_number: issue.number };
  if (active && issue.state === 'closed' && !sameFindings) {
    update.state = 'open';
  } else if (!active && issue.state === 'open') {
    update.state = 'closed';
    update.state_reason = 'completed';
  }
  // Closed issues only need a new report when findings change or clear.
  if (body !== issue.body && (issue.state === 'open' || !sameFindings)) update.body = body;
  if (update.state || update.body) await github.rest.issues.update(update);
};
