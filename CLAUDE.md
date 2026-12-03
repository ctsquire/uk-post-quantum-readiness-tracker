# Project rules

UK post-quantum readiness tracker: a daily, polite scan of UK banks and building societies, central government departments and NHS trusts, measuring post-quantum readiness without crediting organisations for what their CDN does. Read `README.md`, `docs/METHOD.md` and `docs/LIMITATIONS.md` before changing behaviour.

## How work happens
- One issue per session, on a branch named `issue-<N>-<short-name>`, opened as a PR that says `Closes #N`. Follow the github-issue-workflow skill (implement, prove with a green CI run, open a PR, start a fresh review chat). Never merge; Callum merges.
- Never push to `main`, force-push or rewrite history.
- Extra work found along the way becomes a new issue, not scope creep.

## Commands
```sh
make check                               # gofmt, vet, golangci-lint, race tests, list validation (same as CI)
go run ./cmd/pqtracker validate          # check data/organisations
go run ./cmd/pqtracker scan -only <id> -dry-run
go run ./cmd/pqtracker build -out site   # dashboard from data/raw
```
Package downloads are often blocked in cloud sessions. The project deliberately uses only the Go standard library. If you can't run something locally, push the branch and read the GitHub Actions log.

## Rules that must not be broken
- **Raw data is the record.** Never edit or delete files in `data/raw`. Fix assessment rules in `internal/assess` instead; history is recomputed from raw data.
- **Unknown is never "not ready".** Timeouts, errors and skipped probes stay unknown (`internal/tri`).
- **Raw observations and conclusions stay apart.** `internal/result` holds only what was observed; nothing derived is stored.
- **Every host needs a public `https` source** showing it belongs to the organisation. `pqtracker validate` enforces this.
- **Polite scanning only:** ordinary handshakes, limited concurrency, a pause per host, an identifying User-Agent.
- **Tests come with the code.** Scanner behaviour is tested against real local TLS and SMTP servers, not mocks. CI fails on any skipped test.
- **Plain British English** in docs and the dashboard. Explain each technical term the first time it appears. State limits honestly.
- Never commit skills, agent instructions for anyone's account, or personal tooling.
