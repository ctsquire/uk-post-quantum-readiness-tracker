# Contributing

## How work is organised

Every piece of work is a GitHub issue, written so it can be picked up cold:

- **Goal**: what should be true afterwards, in plain English.
- **Context**: links to the code, docs and decisions needed. Don't assume the reader has seen any earlier discussion.
- **Done when**: a checklist someone else can verify.

One issue, one branch, one pull request. That way a person or a fresh Claude chat can take an issue and finish it without the history of other conversations. If work turns up something new, open a new issue rather than widening the current one.

The first batch of issues is drafted in [docs/backlog](docs/backlog). `scripts/create-issues.sh` creates them on GitHub (it needs the GitHub CLI, signed in).

## Before opening a pull request

```sh
make check     # gofmt, go vet, golangci-lint, tests with the race detector, list validation
```

- Reference the issue (`Closes #12`).
- New behaviour needs a test. Scanner behaviour is tested against real local TLS and SMTP servers (see `internal/probe/probe_test.go`), not mocks of the TLS library.
- Never change files in `data/raw`. They are the record of what was observed. If an assessment rule is wrong, fix the rule in `internal/assess` and every past scan is recomputed.
- Every host added to `data/organisations` needs a public `https` source showing it belongs to that organisation.
- Write for a non-specialist reader in user-facing text and docs. Explain a technical term the first time it appears.

## Design rules

- Raw observations and conclusions are kept apart (`internal/result` versus `internal/assess`).
- Unknown is never "not ready" (`internal/tri`).
- No third-party Go modules unless there is a strong reason. The standard library has everything the scanner needs, including hybrid post-quantum TLS.
