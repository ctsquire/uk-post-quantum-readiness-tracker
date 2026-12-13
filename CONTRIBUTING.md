# Contributing

## How work is organised

Every piece of work is a [GitHub issue](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues), written so it can be picked up cold:

- **Why**: the problem, in plain English.
- **What to do**: steps, files and sources, with links. Don't assume the reader has seen any earlier discussion.
- **Done means**: a checklist someone else can verify, including a passing CI run.
- **Depends on**: other issues that must be finished first.

One issue, one branch (`issue-<N>-<short-name>`), one pull request that says `Closes #N`. Every pull request is reviewed by someone, or a fresh Claude chat, that didn't write it. Only the maintainer merges. If work turns up something new, open a new issue rather than widening the current one.

See the [publication handover](docs/publication-handover.md) to monitor dashboard freshness and rebuild the site from saved scans.

Keep draft notes, temporary screenshots and one-off scripts in the repository's root `work/` directory, which Git ignores. Commit the material another contributor needs to run the tracker or reproduce a published result. Use the [private reporting route](SECURITY.md) for sensitive reports.

## Before opening a pull request

```sh
make check     # gofmt, go vet, golangci-lint, tests with the race detector, list validation
               # (CI also fails if any test is skipped)
```

- Reference the issue (`Closes #12`).
- New behaviour needs a test. Scanner behaviour is tested against real local TLS and SMTP servers (see `internal/probe/probe_test.go`), not mocks of the TLS library.
- Never change published raw results (the `scan-results` branch). They are the record of what was observed. If an assessment rule is wrong, fix the rule in `internal/assess` and every past scan is recomputed.
- Every host added to `data/organisations` needs a public `https` source showing it belongs to that organisation.
- For supplementary email evidence, follow the [contact review procedure](docs/paired-coverage.md#maintain-the-evidence). Keep these records separate from the measurement inventory.
- For the [expanded comparison](docs/paired-coverage.md#expanded-comparison), verify separate authorisation covering the whole run and evidence linking the service to the organisation. Check that the saved website and mail records match that organisation and run. Preserve the baseline and collection scope. See the [review of inconclusive results](docs/mail-inconclusive.md) before interpreting gaps.
- When reviewing NHS trust mail domains, use the [mail domain review notes](docs/nhs-mail-review.md) to find earlier evidence and record what changed.
- A host used by more than one organisation on our list (such as `www.gov.uk`) must be marked `"shared": true` in every entry that lists it. Don't mark a host `shared` just because group companies that aren't on our list also use it: a host run by the organisation's own corporate group counts as its own (see [docs/METHOD.md](docs/METHOD.md#1-what-we-connect-to)). Use `note` to explain the relationship and cite a public page if it is unclear. This applies only to companies; for public bodies see the next point.
- If a host is run by a third party (a shared platform, or a hosted service such as an online-banking or sign-in platform sold to many customers) or, for a public body, by another public body (such as an agency's site run by its parent department, or IT run by another NHS trust or a hospital group), add `"operator": "<who runs it>"` and `"operator_source": "<https page showing this>"`. Both are optional, but `operator_source` is required once `operator` is set. For `www.gov.uk` use `"operator": "Government Digital Service"` and `"operator_source": "https://www.gov.uk/help/about-govuk"`. Shared hosts and hosts with an operator never count towards level 3 (see [docs/METHOD.md](docs/METHOD.md#shared-and-hosted-platforms)), so list a department's own services, logins and APIs too wherever there is a public source for them.
- Use `"own_operator_source": "<https page>"` only when a public source identifies the endpoint and establishes that the organisation or its corporate group operates its public TLS service or controls its encryption settings. The ordinary host `source` identifies where the address is published. Network and hosting clues alone leave the operator unverified. See [how to prioritise and review public evidence of TLS control](docs/METHOD.md#reviewing-public-evidence-of-tls-control).
- Write for a non-specialist reader in user-facing text and docs. Explain a technical term the first time it appears.

## Design rules

- Raw observations and conclusions are kept apart (`internal/result` versus `internal/assess`).
- Unknown is never "not ready" (`internal/tri`).
- No third-party Go modules unless there is a strong reason. The standard library has everything the scanner needs, including hybrid post-quantum TLS.

The [maintainer handover](docs/RELEASES.md) covers production promotion, daily refreshes and rollback.
