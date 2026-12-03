# Build the central government list (ministerial and non-ministerial departments)
labels: task, data

## Goal
`data/organisations/central-government.json` lists every UK ministerial and non-ministerial department, with each department's own login services, APIs and mail domains, and a public source for every host.

## Context
- Source list: GOV.UK organisations API, `https://www.gov.uk/api/organisations` (paged; filter `format` = "Ministerial department" or "Non-ministerial department", and `details.govuk_status` = "live"). Use the API URL for each organisation as `register.url` and the slug as `register.identifier`.
- Nearly all departments publish on the shared `www.gov.uk`, so the website entry is `www.gov.uk` with `"shared": true`. What distinguishes departments is their own services (for example HMRC's `www.tax.service.gov.uk`), APIs and mail domains.
- Mail domains: the GOV.UK transparency data "List of .gov.uk domain names" (https://www.gov.uk/government/publications/list-of-gov-uk-domain-names) shows the owner of each domain. Use it as the source, and also cite a page showing addresses in use where possible.
- Rules are enforced by `go run ./cmd/pqtracker validate`. See `internal/orgs/orgs.go`.
- `go run ./cmd/pqtracker discover -host <host>` suggests login and API hosts linked from a page. Suggestions must be checked by hand. Never add a host without a source.

## Done when
- [ ] Every live ministerial and non-ministerial department is listed (about 45). The count and API query date are noted in the file's `description`.
- [ ] Each has at least one mail domain with a source, where one can be found.
- [ ] Login and API hosts added where a public page shows them, each with a source.
- [ ] `pqtracker validate` passes and CI is green.
