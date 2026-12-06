const { managedIssues } = require('./review-issues.cjs');
const { newTrusts } = require('../../scripts/nhs-discovery.cjs');

// Only a complete import reaches this step. Return the open issues for monthly review.
async function queue(github, repo, report, decisions) {
  const candidates = [...newTrusts(report)].filter(([code]) => !decisions.has(code));
  if (!candidates.length) return [];
  const issues = await managedIssues(github, repo);
  const pending = [];
  for (const [code, candidate] of candidates) {
    const marker = `<!-- pqtracker:nhs-discovery:${code} -->`;
    const matches = issues.filter(issue => issue.body?.split(/\r?\n/).includes(marker));
    if (matches.length > 1) throw new Error(`Multiple discovery issues for ${code}`);
    let [issue] = matches;
    if (issue?.state === 'closed') continue;
    if (!issue) {
      const title = `Review newly eligible NHS trust (ODS ${code})`;
      const guide = `https://github.com/${repo.owner}/${repo.repo}/blob/HEAD/data/nhs-discovery/README.md`;
      const body = [
        marker, '', '## Why', '',
        `The scheduled NHS import found an unlisted English trust in [ODS record ${code}](${candidate.register.url}).`,
        '', '## What to do', '',
        `This issue is queued for the monthly Codex review. Follow [the discovery review instructions](${guide}). Check the current register, legal entity and website using official public sources. Distinguish the trust from its group, similarly named bodies and service operators.`,
        '', '## Done means', '',
        `Prepare a pull request with a dated, sourced decision in data/nhs-discovery/${code}.json. For a verified website, run the preparation command to include the sourced register addition. For unresolved or excluded cases, submit the decision alone. Run the repository checks and leave the pull request for independent review.`,
        '', '## Depends on', '', 'The NHS register discovery workflow (#134).',
      ].join('\n');
      ({ data: issue } = await github.rest.issues.create({ ...repo, title, body }));
    }
    pending.push(issue.number);
  }
  return pending;
}

module.exports = { queue };
