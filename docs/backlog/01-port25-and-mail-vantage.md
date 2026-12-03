# Check whether GitHub runners can reach mail servers on port 25, and decide where mail checks run
labels: task, mail, infrastructure

## Goal
Know whether mail-server checks can run from GitHub-hosted runners. If they can't, choose and set up another place to run them, so email results stop being "unknown".

## Context
- Mail servers are reached on TCP port 25. Many clouds block outbound 25 by default (AWS, Google Cloud, Oracle Cloud and others document this). GitHub-hosted runners run in Azure, so this needs testing, not assuming.
- `.github/workflows/port25-check.yml` tries Google and Microsoft mail servers and writes the result to the job summary. Run it with "Run workflow".
- Every scan already tests port 25 first. If blocked, all mail probes are recorded as `skipped` (unknown), never "not ready". See `internal/scan/scan.go` and `docs/LIMITATIONS.md`.

## Done when
- [ ] The port 25 workflow has been run at least twice on different days and the result is recorded in this issue.
- [ ] If open: nothing more to do. Note it in `docs/LIMITATIONS.md`.
- [ ] If blocked: options compared (self-hosted runner on a home machine or small VPS with port 25 open; a separate scheduled mail-only scan that commits its own raw files daily with its own `vantage`). One is chosen and implemented, with `vantage` recorded in the run file.
- [ ] `docs/METHOD.md` and `docs/LIMITATIONS.md` updated to match.
