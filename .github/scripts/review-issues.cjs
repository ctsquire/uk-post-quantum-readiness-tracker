async function managedIssues(github, repo) {
  const issues = await github.paginate(github.rest.issues.listForRepo, { ...repo, state: 'all', per_page: 100 });
  return issues.filter(issue => !issue.pull_request && issue.user?.login === 'github-actions[bot]');
}

module.exports = { managedIssues };
