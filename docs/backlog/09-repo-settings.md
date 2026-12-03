# Repository settings: Pages, branch protection, description
labels: task, infrastructure

## Goal
The GitHub repository is configured so the automation works and the main branch stays green.

## Done when
- [ ] GitHub Pages is enabled with source "GitHub Actions", and the "Publish dashboard" workflow deploys successfully.
- [ ] Branch protection on `main` requires the "Lint, test, validate" check. The daily scan bot can still push `data/raw` (allow GitHub Actions, or have the scan open a PR that auto-merges).
- [ ] Repository description and topics set (post-quantum, tls, uk, open-data, cryptography). The website URL points to the Pages site.
- [ ] Labels used by the backlog exist (task, data, mail, scanner, dashboard, quality, governance, infrastructure, research, correction).
