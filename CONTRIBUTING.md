# Contributing

## How work is organised

Every piece of work is a [GitHub issue](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues), written so it can be picked up cold:

- **Why**: the problem, in plain English.
- **What to do**: steps, files and sources, with links. Don't assume the reader has seen any earlier discussion.
- **Done means**: a checklist someone else can verify, including a passing CI run.
- **Depends on**: other issues that must be finished first.

One issue, one branch (`issue-<N>-<short-name>`), one pull request that says `Closes #N`. Every pull request is reviewed by someone, or a fresh Claude chat, that didn't write it. Only the maintainer merges. If work turns up something new, open a new issue rather than widening the current one.

## Before opening a pull request

```sh
make check     # gofmt, go vet, golangci-lint, tests with the race detector, list validation
               # (CI also fails if any test is skipped)
```

- Reference the issue (`Closes #12`).
- New behaviour needs a test. Scanner behaviour is tested against real local TLS and SMTP servers (see `internal/probe/probe_test.go`), not mocks of the TLS library.
- Never change published raw results (the `scan-results` branch). They are the record of what was observed. If an assessment rule is wrong, fix the rule in `internal/assess` and every past scan is recomputed.
- Every host added to `data/organisations` needs a public `https` source showing it belongs to that organisation.
- Write for a non-specialist reader in user-facing text and docs. Explain a technical term the first time it appears.

## Design rules

- Raw observations and conclusions are kept apart (`internal/result` versus `internal/assess`).
- Unknown is never "not ready" (`internal/tri`).
- No third-party Go modules unless there is a strong reason. The standard library has everything the scanner needs, including hybrid post-quantum TLS.
