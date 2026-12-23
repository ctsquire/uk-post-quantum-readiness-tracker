# How we measure

This page describes exactly what the scanner does and how results become levels. If the code and this page ever disagree, that's a bug. Please [open an issue](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues).

### Sector coverage

The [catalogue](../internal/orgs/sectors.go) gives each sector a scope and a stable identifier. Three sectors use the full organisation register. Twelve sectors have [sample UK organisations](../internal/dashboard/directory.json). Planned sectors have no entries.

For companies and limited liability partnerships, check the legal name, number and active status at Companies House. Match the entity to a first-party source and record the review date. A display name may represent a brand or group. For example, [Glencore](https://www.glencore.com/who-we-are/transparency/group-entities) lists [Glencore UK Ltd.](https://find-and-update.company-information.service.gov.uk/company/01170825). The group link establishes identity only. Each entry also links to a website we visit daily. These visits do not change readiness levels or chart totals. A full assessment requires a separate register review, including service attribution and the evidence rules below.

The hand-reviewed sample, checked on 12 December 2026, includes all 36 English metropolitan district councils and two UK organisations in each of the other eleven sectors with website visits only. We chose examples with public evidence of identity. Other members of the reviewed daily lists are [enrolled automatically](website-enrolment.md) where a public source links their exact identifier to an official website. The sample cannot establish the proportion of organisations covered in each sector.

| Sector | Examples in the sample |
| --- | --- |
| Energy and commodity trading | Glencore and Shell |
| Energy and utilities | EDF and Octopus Energy |
| Telecommunications | BT and Vodafone |
| Insurance | Allianz and Aviva |
| Retail | Tesco and Sainsbury's |
| Transport | easyJet and British Airways |
| Technology | Sage and Softcat |
| Pharmaceuticals | AstraZeneca and GSK |
| Manufacturing | Brompton and Jaguar Land Rover |
| Education | BPP University and The University of Law |
| Professional services | Deloitte and PwC |
| Local government | [All 36 English metropolitan district councils](councils.md) |

For English higher education providers, check the [Office for Students register](https://www.officeforstudents.org.uk/for-providers/regulatory-resources/the-ofs-register/). For English councils, match the official website and authority name to the Planning Data entity, as for [Birmingham](https://www.planning.data.gov.uk/entity/44) and [Leeds](https://www.planning.data.gov.uk/entity/195). Council records use their Planning Data identifier and link directly to the council website.

Use the legal entity's activity to select one sector, even when the wider group operates in several. Check the registration number against the source where available, including after a name change. For insurers, confirm PRA authorisation. Recheck both links when updating an entry and remove it if the evidence no longer supports inclusion.

### Daily directory visits

Each full daily run makes one HTTPS request for headers (HEAD) to each first-party link in the directory shipped with the promoted release: the 58 hand-reviewed entries and the websites enrolled automatically from public registers (see [website enrolment](website-enrolment.md)). Up to 16 requests run at once, and an address shared by several entries is requested once per run. These can include a group, help or careers site. We check the original connection only, using the standard Go client settings, certificate verification and a ten-second timeout. We do not follow redirects or save headers, page content or cookies. Even an HTTP error response can establish which key exchange the verified connection used.

A recognised hybrid key exchange means this particular connection used post-quantum protection. A different exchange tells us only what the client and site agreed on that visit. A failed request or an unreported exchange leaves the result unknown. Results concern the named site only. They cannot establish who controls its encryption or whether a subsidiary, login, API or email service is protected.

The daily workflow enables visits with `PQTRACKER_DAILY_WEBSITES=1`. Local scans default to off. Single-organisation scans, dry runs and dashboard builds never make directory visits. The raw run metadata, per-run JSON and `data/latest.json` include `website_visits` when available. Each record identifies the organisation, exact link, UTC attempt time, whether we received a verified HTTPS response and the negotiated group when available. The dashboard matches both identity and URL to the latest run. It never carries a result across a link change or backfills an earlier run.

## 1. What we connect to

For each organisation, the [curated list](../data/organisations) gives:

- one **website** host (the main public site)
- any **login** hosts (for example online banking or a citizen sign-in service)
- any **API** hosts (published addresses other software connects to)
- any **mail domains** (the part after the @ in its email addresses)

The [reference-only policy](../internal/orgs/reference_only.json) keeps three reviewed entries in the register outside the measurement inventory. The daily collector, the command-line scanner and the assessment all match the organisation, role and address together.

| Organisation | Role | Address kept for reference |
|---|---|---|
| Food Standards Agency | API | `api.ratings.food.gov.uk` |
| Monzo Bank Limited | API | `openbanking.monzo.com` |
| Monzo Bank Limited | Email domain | `monzo.com` |

Monzo's website at `monzo.com` and login at `web.monzo.com` remain in scope. The organisation pages show the reference entries separately with their sources. In the derived JSON they appear under `reference_only`, separate from `endpoints`.

For mail domains in scope, we look up the domain's MX records. These are the DNS entries that say which servers receive its email. We check up to five, best first.

We probe each **host name** once per run, however many times it appears on the list, and show the result everywhere it is used:

- When several organisations share a host (every government department's website is on www.gov.uk), the result is shown for each of them, marked "shared".
- When one host is listed under more than one role (for example as both a website and a login), it is probed once and the result is shown under each role.
- When several mail domains use the same mail server, that server is probed once. This is common: hosted email-security services such as Mimecast and Proofpoint receive mail for hundreds of organisations through the same few servers. The result is shown for every domain that uses it.

The raw results still hold one line per address and role, or per mail domain and mail server, so each organisation's result can be read on its own. Lines that came from the same host in the same run carry identical observations, because they come from the same connections.

A host used by more than one organisation on our list must be marked `"shared": true` for every organisation that uses it, or validation fails.

A host can also be run by someone other than the organisation even when only one organisation on our list uses it, for example online banking that a small bank buys from a hosted banking platform. The list can say so with two optional fields on the host:

- `operator`: the name of whoever actually runs it (for www.gov.uk, the Government Digital Service, or GDS)
- `operator_source`: a public `https` page that shows this. It is required whenever `operator` is set.

For organisational control, use `own_operator_source`: a public HTTPS source that identifies the endpoint being assessed and shows that the organisation or its corporate group operates the public TLS service or controls its encryption configuration. Examples include a technical service description that names the address and its operator, or a provider document that ties the address and its TLS settings to the organisation. A page that only lists the address, a certificate, a domain registration, a network owner, or a statement that a company belongs to a group is insufficient.

**Group companies.** A host run by the organisation's own corporate group (its parent company, a subsidiary or a sister company) counts as the organisation's own, even if other group companies that aren't on our list use it too. For example, Bank of Ireland UK's online banking is run by the Bank of Ireland group and also used by Bank of Ireland in the Republic of Ireland. Changing it is a decision the group makes for itself, not one a supplier makes for all its customers. So don't mark such a host `shared` (that is only for a host used by more than one organisation **on our list**) and don't give it an `operator`. Use `own_operator_source` to document which group company controls the endpoint. Use `note` for context about the group's relationship to the organisation and cite a public source if the relationship is unclear. If two organisations on our list share it, it must still be marked `shared`, and then it doesn't count towards level 3 for either. We are deliberately cautious here: one host shared by two listed organisations can't show which of them acted, so neither gets level 3 from it, even when their group runs it. This also keeps `shared` a plain fact that validation can check. Group companies on our list that use different host names (for example two brands of one banking group, each with its own login address) are each judged on their own hosts.

This rule is only for companies in one corporate group. For public bodies, treat a host run by another public body as having an `operator`. That covers an agency's site run by its parent department, a trust whose IT is run by another trust or by a hospital group, and services such as GOV.UK One Login run by the Government Digital Service.

Section 5 explains how shared hosts and hosts with an operator affect the levels.

For websites and mail exchangers, we use the first public IPv4 address returned by DNS, or the first public IPv6 address if there is no eligible IPv4 address. We treat IPv4-mapped addresses as IPv4 and exclude private, local and special-purpose address space. The network-owner lookup and every connection to that host use the selected address for the run. If no address qualifies, the probes are skipped and readiness remains unknown.

## 2. The probes

A **probe** is one ordinary connection setup (a "TLS handshake") in which we offer the server a deliberately narrow set of options. The server's answer then tells us one specific thing.

| Probe | We offer | A completed handshake means |
|---|---|---|
| `baseline` | TLS 1.2–1.3, with post-quantum preferred and classic methods as fallback (what a current browser sends) | The server works with an ordinary modern client |
| `pq_only` | TLS 1.3 with **only** X25519MLKEM768 | The server supports that hybrid post-quantum key exchange |
| `pq_p256_mlkem768`, `pq_p384_mlkem1024` | TLS 1.3 with only the named hybrid group | The server supports that hybrid group |
| `tls13_classical` | TLS 1.3 with only classic key exchange | The server supports TLS 1.3 |
| `tls12_fs` | TLS 1.2 with only forward-secret cipher suites | The server supports TLS 1.2 with forward secrecy |
| `tls12_nofs` | TLS 1.2 with only RSA key exchange (no forward secrecy) | The server accepts connections without forward secrecy |
| `tls11`, `tls10` | Only that retired version | The server still accepts a retired version |

Mail servers get `baseline`, the three hybrid probes and `tls13_classical`. Each mail probe needs a separate mail conversation (greeting, EHLO, STARTTLS), and we keep those to a minimum. We record the first conversation's greeting and STARTTLS offer. If any mail probe completes a TLS handshake, we mark encryption as “yes”, even if the first greeting failed.

The raw result records the negotiated key exchange group as `key_exchange` when the TLS library reports it. A successful baseline using a tested hybrid group or any successful hybrid-only probe establishes support. A negative assessment requires all three hybrid probes to be negative; a missing or inconclusive probe leaves it Unknown unless another observation establishes support. Older records have no new probes and therefore cannot establish a negative for all three. The baseline is Go's default offer, not a promise to reproduce every browser's preferences.

For websites we also make **one ordinary request** for the homepage. We record its status and redirect target. We don't follow redirects. New scans keep only the part of a response header that helps identify which CDN or load balancer answered. For example, the record keeps `awselb` from an AWS load balancer's server name. For headers such as `CF-Ray`, it records `present` because the header name alone identifies the provider. Cookies, request identifiers and software versions are excluded from the stored headers.

Two other headers record security and connection settings. For `Strict-Transport-Security` we keep the usual settings for requiring HTTPS (duration, coverage of subdomains and preloading). For `Alt-Svc` we keep ordinary HTTP/2 or HTTP/3 alternatives on the same host, or the instruction to clear them. If either value contains other details or exceeds 300 bytes, we record only `present`. Earlier published scans retain their original headers.

We record the certificates the server sends and check them separately against standard trusted roots for the host name. A bad certificate is reported as such. It never hides the key-exchange result.

## 3. How each handshake ends

| Outcome | Meaning | Treated as |
|---|---|---|
| `accepted` | Handshake completed | Yes |
| `rejected` | The server explicitly refused (a TLS alert), or answered with terms we didn't offer | Usually No. Hybrid-only and retired-version probes have exceptions below. |
| `closed` | The server dropped the connection without explanation | Unknown for retired-version probes; for other probes, No **only if** the `baseline` handshake to the same address worked in the same run. Otherwise Unknown |
| `error` | Couldn't connect, timed out, DNS failure, TCP reset, or another problem before encryption was established | Unknown |
| `skipped` | Not attempted (for example, port 25 blocked where the scan ran) | Unknown |

Each probe that ends in `error` or `closed` is retried once after a pause.

When the server refuses with a **TLS alert** (a short coded message saying why it is ending the handshake), the raw record keeps the alert's name as listed in the [IANA TLS Alerts registry](https://www.iana.org/assignments/tls-parameters/tls-parameters.xhtml#tls-parameters-6), for example `protocol_version` or `handshake_failure`. The raw record only says which alert arrived. What it means is decided at assessment time.

On a hybrid-only probe, `unexpected_message` means the server received a TLS message it did not expect. Whether it supports the offered key exchange is still **Unknown**, even if an ordinary connection succeeded using a classical key exchange. A successful hybrid handshake on any probe that offers it establishes **Yes**.

**Retired versions (`tls10`, `tls11`) need a closer look.** Our scanner is built on Go's TLS library, which can't offer some old cipher suites (the "recipes" for encryption that client and server must agree on). It has never had the `DHE` family, Camellia or SEED, for example. A server that still accepts TLS 1.0, but only with one of those, will refuse our offer. That refusal says nothing about whether TLS 1.0 is switched off. So for these two probes a refusal counts as **No** only when it shows the version itself was refused:

| The server… | Treated as |
|---|---|
| sent the `protocol_version` alert ("I don't support that version") | No |
| answered with a different version from the one we offered | No |
| sent any other alert, such as `handshake_failure` ("we have nothing in common", which may only mean our cipher suites) | Unknown, with the reason shown |
| refused in a run made before alert names were recorded (raw format version 1) | Unknown, with the reason shown |

A hang-up (`closed`) on either retired-version probe is **Unknown**, even when the baseline worked: it does not tell us whether the server rejected the version or some other part of our offer. A successful TLS 1.2 handshake, or the time taken to close, cannot establish which was the reason. This can withhold level 1 for servers that really have disabled the old versions. Other probes are unaffected: for them, a refusal of what we offered is exactly the answer we're after.

## 4. Who handles the connection

The assessment combines stored scan observations with the current curated list. It checks the following evidence in order:

1. **Hosted platforms.** Some services are bought ready-made and run entirely by the provider, who chooses the encryption settings for every customer. We recognise a short list of these from the host's own name or its DNS alias: Microsoft Entra ID and Azure AD B2C (`login.microsoftonline.com`, `*.b2clogin.com`, `*.ciamlogin.com`), Okta (`*.okta.com`, `*.okta-emea.com`), Auth0 (`*.auth0.com`) and Salesforce (`*.my.salesforce.com`, `*.my.site.com`, `*.force.com`, `*.siteforce.com`). Each is in the providers' own instructions to customers. These are labelled **hosted platform** and treated like a CDN.
2. **DNS alias.** If the host's canonical name points into a known CDN (for example `*.cdn.cloudflare.net`, `*.edgekey.net` for Akamai, `*.fastly.net`, `*.cloudfront.net`, `*.azurefd.net`), it's that CDN.
3. **Response headers.** CDNs stamp their own headers, for example `CF-Ray` (Cloudflare), `X-Amz-Cf-Id` (CloudFront), `X-Azure-Ref` (Azure Front Door), `Akamai-GRN` (Akamai), `X-Served-By` with `X-Timer` (Fastly), and `Via: … google` (Google's front end).
4. **Network owner (ASN).** We look up who announces the address using Team Cymru's public IP-to-ASN service. Addresses on networks that only run CDN services (for example Cloudflare AS13335, Akamai AS20940, Fastly AS54113) count as CDN.
5. **Curated operator evidence.** Where observations do not identify a recognised CDN or platform, a public `own_operator_source` can establish organisational control. Shared hosts and hosts with a curated third-party operator cannot qualify.
6. **Unverified operator.** An unfamiliar DNS alias or network, a cloud load balancer, or a response with no recognised CDN headers can suggest where the service is hosted. These observations cannot establish who controls its encryption settings. The tracker shows the observations and labels the operator unverified where the curated list offers no attribution.

For mail, hosted email and email-security services (Microsoft 365, Google Workspace, Mimecast, Proofpoint and others) are recognised from their MX host names and labelled as such. Other mail operators remain unverified.

### Reviewing public evidence of TLS control

Save the [latest assessed results](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/latest.json) as `latest.json`. Keep the run ID and register revision with your review. Run this Python 3 example in the same directory to group unverified web addresses by priority. It skips mail, missing observations, shared hosts, named operators and recognised providers.

```python
import json
from pathlib import Path

run = json.loads(Path("latest.json").read_bytes())
queue = set()
for org in run["organisations"]:
    for e in org["endpoints"]:
        if e["role"] == "mail" or e.get("missing_observation") or e.get("shared"):
            continue
        if e.get("operator") or e["terminator"]["kind"] != "unknown":
            continue
        priority = 3
        if e["pq"] == "yes":
            priority = 1 if org["level"] == 2 and org["at_least"] else 2
        queue.add((priority, org["id"], e["host"], e["role"], e["pq"]))
for row in sorted(queue):
    print(*row)
```

1. **Prioritise.** Start with positive results for organisations shown as “at least 2” (priority 1). Confirming control there could establish level 3. Then review other positives (2), followed by negative and unknown results (3). The same evidence standard applies to all three groups.
2. **Verify the exact host.** Check the current listing and look for an official service description or provider document naming the host and saying who runs its public TLS service or controls its settings. A successful connection, a published address or a hosting clue alone cannot establish control. Check group relationships and the rules for public bodies in [section 1](#1-what-we-connect-to).
3. **Record the decision.** Keep the address `source`. Add the public HTTPS link as `own_operator_source` only for verified organisational or corporate group control. For a third party use `operator` and `operator_source`. Leave uncertain cases unverified. In the review issue or pull request, record the date, organisation, host, role, sources checked and what each establishes or leaves open.
4. **Check and maintain.** Run `go run ./cmd/pqtracker validate` and rebuild from saved results. Check the endpoint’s `terminator`, the headline counts and the organisation’s level. Recheck existing sources during register reviews and whenever the host or provider changes. Replace or remove evidence that no longer supports the claim, then rebuild. The current register applies to past runs too.

## 5. From endpoints to levels

For each address we derive: reachable, post-quantum, TLS 1.3, retired TLS accepted, no-forward-secrecy accepted, encrypted (mail only: STARTTLS offered), certificate key, post-quantum certificate seen, certificate valid. Each is yes, no or unknown.

For web addresses, TLS 1.3 is **yes** if the `baseline` connection agrees TLS 1.3, or if `tls13_classical` or any hybrid-only probe completes. It is **no** only when `tls13_classical` counts as no and the post-quantum result is also no. If the post-quantum result is unknown, TLS 1.3 stays **unknown** too, because the server might support TLS 1.3 with hybrid key exchange only.

Levels then climb in order. A definite **no** stops the climb. An **unknown** stops it too and marks the result "at least" (≥).

| To reach | Test |
|---|---|
| Level 1 | Every web address (website, login, API) supports TLS 1.3, and none accepts TLS 1.0 or 1.1 |
| Level 2 | The main website accepts post-quantum key exchange |
| Level 3 | At least one web address under **documented organisational control** accepts it (see "Shared and hosted platforms" below) |
| Level 4 | Every web address **and** every mail server in scope accepts it. An organisation with no mail domain in scope can't be confirmed at level 4 |

If the main website couldn't be reached, or level 1 couldn't be checked, **no level** is given.

When replaying a saved scan, we use the current measurement inventory. Reference-only entries have no effect on the level.

- For web addresses we match the organisation, host name and role recorded together in that scan. If a login was added later, or an address changed roles, its result for the new listing is unknown. A missing observation leaves the level 1 test unknown unless another result already rules it out.
- For email we match the organisation and mail domain in scope, including every mail server recorded for that domain. A missing observation for a domain leaves level 4 unconfirmed unless another result already rules it out.

### Shared and hosted platforms

The levels must not give an organisation credit for work someone else did. Three kinds of host are run by someone else:

- a **CDN** (section 4)
- a **hosted platform** (section 4, item 1)
- a **shared host** (marked `"shared": true` in the list, or probed for more than one organisation in that run) or a host with an **operator** named in the list (section 1)

Documented control by an organisation's own corporate group also qualifies (section 1, "Group companies").

How each level treats them:

| Level | CDN | Hosted platform | Shared host, or operator named |
|---|---|---|---|
| 1 (basics) | Counts | Counts | Counts. Visitors use it, so outdated encryption there matters. The reason names the platform. |
| 2 (main website) | Counts, and the reason names the CDN | Counts, and the reason names the platform | Counts, but the reason says this step describes the shared platform, not the organisation. For example: "The main website, www.gov.uk, is a shared platform run by Government Digital Service, so this step describes that platform, not Department for Work and Pensions itself". |
| 3 (documented control) | Counts as **no** | Counts as **no** | **Left out** entirely. It never counts for anyone. |
| 4 (everywhere) | Counts | Counts | Counts. Visitors really are protected there. |

Because level 2 still depends on the main website, a shared website matters for everyone on it. If GOV.UK stopped accepting post-quantum key exchange, every department whose website is www.gov.uk would stop at level 1 at most, even one whose own login is post-quantum. That reflects what its visitors would get.

For level 3, if **every** web host in scope for an organisation is shared or has a named operator, there is nothing of its own to check. The organisation is then shown as "at least 2" (≥ 2), with a reason saying this is a gap in our list, not a finding. This is common for government departments whose only listed host is www.gov.uk until their own services are added. A known CDN or hosted platform counts as No for this step. An unverified operator with a positive or unknown post-quantum result leaves level 3 unknown unless another endpoint qualifies. An endpoint with a confirmed negative result cannot qualify regardless of who runs it.

The dashboard counts each web host once. It shows post-quantum results with unverified operators separately from unknown or conflicting probe results. A positive result on a shared host, hosted platform or host with a named third-party operator counts under shared or hosted platforms. Recognised CDN results count under CDN.

In the derived JSON, `web_hosts.total` counts all distinct web host names recorded in the run. `web_hosts.documented_control` counts how many of those hosts have documented organisational control. A host counts once across roles, even if its post-quantum result is negative, unknown or conflicting. Shared hosts, named third-party operators, recognised CDNs and hosted platforms take precedence over a control source. A zero count means we lack qualifying evidence to confirm level 3 and therefore level 4, however many hosts accepted post-quantum key exchange.

`web_hosts.pq_own` counts only the hosts with both documented control and a positive result. `web_hosts.pq_terminator_unknown` counts positive web hosts whose operators could not be verified. Each endpoint's `terminator` shows the classification and observations, with a `source` link for `kind: "own"`. A curated third-party operator appears in `operator` and `operator_source`. The CSV's `own_server_pq` also uses the level 3 rule. Each build applies the current evidence and rules to stored runs.

Accepting connections without forward secrecy is reported separately and doesn't affect the level. It's common for compatibility reasons, and counting it would put most organisations at level 0 for something unrelated to quantum risk.

An organisation that puts everything behind a CDN or a hosted platform can't pass level 2 on this scale, even if every connection is protected. That is deliberate: the levels describe the organisation's own systems. The separate coverage columns show the full picture.

### Web TLS and certificate summaries

The last three columns in the organisation table cover the listed websites, logins and APIs only. The same fields appear in the CSV and in each organisation's `coverage` object in the JSON.

| Field | Meaning |
|---|---|
| `all_web_tls13` | Yes if every web address supports TLS 1.3. No if any web address lacks support. |
| `any_legacy_tls` | Yes if any web address accepts TLS 1.0 or 1.1. No if every web address refuses both retired versions. |
| `cert_keys` | The distinct key types seen in web server certificates, in sorted order. The CSV separates them with a semicolon and a space. |

The two TLS fields are `unknown` when the web results cannot settle the question. A mail server can lack TLS 1.3 or present a different certificate key without changing any of these three fields.

Expand the organisation's details on the dashboard to see individual mail results. In the JSON, look for `tls13` and `cert_key` on entries with `role` set to `mail` in the organisation's `endpoints` list.

### Endpoint inventory and measurement coverage

The dashboard counts each organisation once per role (website, login, API or
email), within its sector and overall. Listed means the current measurement inventory has
at least one address for the role, or at least one email domain for email.
Conclusive means the scan gives a definite yes or no on post-quantum key
exchange for at least one currently listed address in that role, or for at
least one mail server serving a currently listed email domain. A shared address
can contribute to each organisation that lists it. One conclusive observation
can coexist with missing or inconclusive results for other addresses in the role.

Excluding the three reference entries reduces the API denominator from five
organisations to three and the email denominator from 126 to 125 for the
11 December 2026 register. The total stays at 384 organisations. We apply
the same scope to earlier runs without changing the raw observations.

The gap between total and listed counts organisations with no inventory for the
role. The gap between listed and conclusive counts organisations with inventory
but without a definite observation for the role. The per-organisation
`has_*_listed` and `*_conclusive` fields in the CSV and JSON exports reproduce
these counts (use `mail` for email).

## 6. Politeness

| Setting | Daily scan |
|---|---|
| Hosts probed at once | 8 (different hosts; one host is never probed by two of these at the same time) |
| Pause between connections to the same host | 1 second |
| Handshake timeout | 10 seconds (45 seconds for mail servers, which sometimes delay their greeting) |
| Retries | 1 |
| Identification | HTTP User-Agent names the project and links here; mail servers are greeted with `EHLO pqtracker.invalid` |

All the connections to one host name are made one after another, never side by side, with the pause above between each one. The order is: the web probes, then the homepage request, then (if the host is also a mail server) the mail probes. A full web check is nine handshakes and one homepage request per host, spread over about ten seconds. A mail server gets five mail conversations per run, whichever and however many mail domains it serves.

The pause applies to a host *name*. Two different names that lead to the same server (for example two mail server names a hosting company points at one machine) are treated as different hosts, so they can be probed at the same time.

## 7. Files

Published runs are kept on the [`scan-results` branch](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/scan-results/data/raw) of the repository, under `data/raw`. Running the scanner yourself writes to `data/raw` in your own copy.

- `data/raw/<year>/<run-id>.run.json` holds the run details: when, scanner version, where it ran, whether port 25 was open, and the settings above.
- `data/raw/<year>/<run-id>.jsonl.gz` holds gzip-compressed lines, one per address with everything observed. Older runs remain as uncompressed `.jsonl` files; the tracker reads both formats.
- The published site has `data/latest.json`, `data/latest.csv`, `data/history.json` and `data/runs/<run-id>.json`, all derived from the raw files. These exports record the raw run ID, scanner version, register revisions and the commit used for scoring and rendering. The site also publishes its build inputs in `data/build.json`. See the [release procedure](RELEASES.md) for how these inputs are selected.
- In the run summaries, `level_counts` counts each organisation once by its reported level (0–4, then no level). `level_at_least_counts` gives the subset reported as a lower bound, indexed by minimum level (0–4). Subtract that subset at each level to get the exact-level counts shown on the dashboard. The history export uses the same fields with an `_all` suffix for the overall counts. In the CSV, `at_least` marks lower bounds and a blank `level` means no level could be measured.
- The CSV keeps spaces, commas and quotation marks in text fields. It uses standard CSV quoting so a comma inside a name stays in the same cell. If text begins with `=`, `+`, `-` or `@`, even after whitespace, control characters or a byte-order mark, the export puts an apostrophe before the entire value. This keeps formula-like text literal when a spreadsheet opens the file. Some readers display the apostrophe. Use the JSON export for exact source strings.
- In an Aspose.Cells 26.11 CSV import with formula recognition and numeric conversion enabled, the protected value `'=1+1` was a text cell showing the apostrophe. A populated `level` imported as a number and `true` and `false` as booleans. Spreadsheet import settings can affect type detection. Select text for identifiers if their formatting matters.

For a redirect, the raw HTTP record keeps the response status and the same attribution and security headers as any other response. The status establishes that the original server answered. Its headers can identify who handled that connection. The destination is never contacted. Its URL adds no evidence about the original connection, so new records omit `http.location`. Older records with that field still load. The interactive `discover` command can show a destination host from the response it just received.

Connection diagnostics use the existing `error` string on DNS, network ownership, HTTP, SMTP, TLS probes and the port 25 check. Success omits the field. A failure records one of these short reasons.

| Stage | Possible reasons |
|---|---|
| Transport | `connection timed out`, `operation cancelled`, `connection refused`, `connection reset`, `connection closed`, `could not connect` |
| Lookup or skipped probe | `DNS lookup failed`, `network ownership record unavailable`, `no address available`, `no eligible public IP address`, `no MX records`, `port 25 is blocked where this scan ran` |
| Web or mail conversation | `HTTP request failed`, `SMTP greeting or negotiation failed`, `server does not offer STARTTLS`, `SMTP reply line exceeds 512 bytes`, `SMTP reply exceeds 16 KiB` |
| TLS | `TLS alert`, `server selected unsupported protocol version`, `TLS negotiation refused`, `invalid TLS record`, `TLS handshake failed` |

The probe's `outcome` records whether the server accepted, explicitly refused, closed the connection, or gave no usable answer. A TCP connection refusal or reset leaves TLS support unknown. The separate `alert` field identifies a TLS alert received from the server. The derived endpoint lists DNS and probe reasons under `unknowns`. When rebuilding older runs, it describes unrecognised error text by the operation that failed. The same rule applies to the run summary's port 25 error. Certificate validation is a separate observation.

The raw format has a version number (`schema`). Readers refuse versions they don't understand rather than guessing. Older versions are still read, because published runs are never rewritten. Where an older run lacks something a newer rule needs, that answer is Unknown.

| `schema` | Change |
|---|---|
| 1 | First published format |
| 2 | Each probe records the name of the TLS alert the server sent (`alert`), if any |
| 3 | Run metadata can include daily directory website visits. Older runs have no visit data. |
