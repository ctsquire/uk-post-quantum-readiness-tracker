# Website and incoming email coverage

[Coverage dashboard](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/paired-coverage.html) Â· [JSON](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/paired-coverage.json) Â· [CSV](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/paired-coverage.csv)

**How much of the register can we compare?** Divide `paired` by the total number of organisations in the [assessment register](INDEX.md#scope-and-inclusion-review), including those with no mail in scope. For a sector use its own register total. The separate website directory stays outside both counts. A rate with a zero denominator is undefined.

A pair requires conclusive answers for the main website and incoming email in the **same run**. Either answer can be positive or negative. One positive mail server establishes support. A negative requires conclusive negatives across all listed domains and checked servers. A negative on one route alongside an unknown on another leaves email unresolved unless a positive is available. This explains why the [endpoint inventory](METHOD.md#endpoint-inventory-and-measurement-coverage) can show more organisations with a definite mail result.

## Read the downloads

The CSV has one `all` row followed by sector rows for each run, oldest first. Use `run_id` as the key across reports. Several runs can share a date. Check each row against the JSON `comparison` or its sector equivalent.

| CSV fields | Interpretation |
| --- | --- |
| `website_conclusive`, `mail_conclusive` | Add the corresponding JSON `yes` and `no` counts. Each service can have results outside the paired sample. |
| `paired`, `no_mail`, `inconclusive` | Sum to `total`. The last group has mail in scope and at least one unresolved service. |
| `target`, `gap` | Overall goal of 300 pairs and the additional pairs needed, floored at zero. Blank for sectors. The most pairs possible under baseline scope is `total - no_mail`. |

JSON `gaps` shows whether the website, email or both were unresolved. Two further counts can overlap. `missing_records` counts organisations missing an expected record for an unresolved service. `partial_negatives` counts those with unresolved email and at least one negative mail result.

For websites (HTTPS) and incoming email (SMTP), `infrastructure` counts distinct observed host names, including unresolved results. A shared host serves several organisations. Count each organisation using shared hosts once per protocol. `largest_host` gives the most organisations on any one name. `controlled_hosts` counts unshared websites with [documented control of encryption](METHOD.md#4-who-handles-the-connection). For mail this field is `null` because control is unassessed. Different names can share infrastructure. These observations cannot establish independent deployments or UK adoption rates. See the [research comparison and provider analysis](RESEARCH.md).

## Maintain the evidence

JSON `register` describes the current register separately from the run series. Each organisation counts once under `in_scope`, `reference_only`, `documented`, `unverified` or `missing`. Only the first can supply a baseline pair. The `evidence` array contains the supplementary reviews for documented and unverified relationships. For example, [trust contacts](nhs-mail-review.md) can document use of NHSmail. One named service can support many trusts. A contact establishes neither exclusive use nor control and adds no observation or readiness credit.

1. Check the organisation's identity, [exclusions and opt-outs](CORRECTIONS.md) and [bank review guidance](bank-review.md). Never infer email use from a website name.
2. For organisations without listed or reference-only mail, keep one primary review per `org_id` in the [evidence file](../data/organisations/evidence/mail.json), sorted by ID. Cite an official HTTPS `source`, give the actual `reviewed` date (YYYY-MM-DD) and explain the `relationship` without publishing mailbox addresses.
3. For banks and building societies include the exact firm reference number in `register_id`. Use `identity_source` for an additional official link confirming the legal entity or trading name. The [bank review](bank-review.md#review-on-13-december-2026) explains the evidence and source limitations.
4. Set `confidence` to `documented` for a supported `category` of `organisation_specific`, `published_contact`, `shared_national`, `commercial` or `group`. A published contact alone leaves the domain's attribution open. Give a consistent `service` name only for the last three categories. A group may handle one kind of enquiry without operating the mail infrastructure. The report groups documented services by category and name. Use `unverified` with `indirect` confidence for unresolved attribution. Omit unsupported entries.
5. Check the oldest reviews first and revisit corrections, transfers or changed sources. The review date range covers supplementary evidence only. Remove obsolete entries, including when mail becomes listed. Run `make check` and request [independent review](../CONTRIBUTING.md). Evidence changes never authorise collection.

## Expanded comparison

Schema 2 retains the original method 1 series in `runs`. Match `expanded` by `run_id`. Both series use the same register and pairing rule. The second series admits an additional email relationship only for an organisation with separate, dated authority. Readiness levels, the research series, collection inventory and raw history stay unchanged. Older schema 1 downloads contain the baseline alone.

The [authorisation register](../data/organisations/evidence/mail-authorisations.csv) starts empty. Missing files grant nothing. The collector never reads these permissions. Neither this report nor a merge or release authorises new collection.

### Reviewing an application

1. Check the official identity, corrections, exclusions, withdrawal history and documented relationship. A contact page, a participant claim, a common host or an email provider name cannot authorise assessment. A separate proposed change must show authority for the exact service, observation period, use and publication, and evidence linking each organisation to that service. Check shared services with their responsible operator. Keep confidential material out of the repository. If the authority or attribution is unclear, omit the row.
2. Require independent review of the public HTTPS records in `authority_source` and `attribution_source`. They must be distinct from the contact and identity sources. The loader checks link structure and rejects repeated documents even with different query strings or fragments. A reviewer must establish the substance of the documents. The build never fetches them.
3. Use one row per approved organisation, sorted by `org_id`, with the exact `register_id` (FRN or ODS). `evidence_sha256` binds the full review via Go's `orgs.MailEvidenceDigest` (SHA-256 of the JSON encoding of the typed record). The inclusive UTC dates `valid_from` and `valid_until` must cover the whole run and start no earlier than the review. Remove the row on withdrawal, opt-out or reassignment, including partial withdrawals. Recheck before renewal or a change of evidence. Rebuild with the original pinned register to reproduce earlier publications.
4. Use an opaque `service_id` and the lowercase SHA-256 digest of the approved saved `mail_for` value in `mail_for_sha256` (trim space, strip a final dot, lowercase). These digests are public identifiers and offer no anonymity. Each binding has one ID and vice versa. A named national service must use a single consistent ID. All NHSmail relationships therefore describe one service. A group contact establishes only the documented function.
5. Validate and replay saved data offline. Never retrofit membership, rewrite a run, add reference-only mail or infer an address from an organisation's name. Any future collection requires its own approval and responsible measurement review.

### Reading the result

An active approval moves one organisation from `no_mail` into the expanded comparison. Without sufficient observations it is inconclusive. `authorised` counts these approvals, `observed` counts members with a matching mail record including failed observations, and `added` counts additional conclusive pairs. `shared_pairs` counts additions using a service with multiple active approvals. `services` and `observed_services` count distinct supplementary services. The separate `infrastructure` totals count distinct host names across both inventories.

Both records must name the organisation, match the service and role, and come from the same run and UTC day. A shared record may explicitly name multiple subscribers. An unlisted subscriber inherits nothing. The build checks record counts and exact observation times. The normal endpoint rules determine support. Contradictory observations on the same service and host remain unknown. A missing route or missing membership prevents an all-negative verdict. A confirmed positive on another route can still establish support. A collector-side mail block cannot add a pair.

The CSV appends `expanded_paired` and `added` for every row and `expanded_gap` and `stretch_gap` for overall rows. Gaps to 300 and 340 stop at zero. The baseline `causes` partition assigns each inconclusive organisation one recorded symptom. Mixed indicates multiple categories, including a missing record alongside another symptom. Collector blocks are separate from service failures. Other includes absent or unrecognised diagnostics. See the [investigation of the 37 inconclusive results](mail-inconclusive.md).

## Reproduce a publication

Follow the [saved-run build instructions](research-data.md#reproduce-a-run) using the release and revisions in `build`. Keep `schema_version`, `method_version` and the run ID with the results. Every build replays the current register against each saved run independently. Historical counts can change between builds. Older registers without the evidence file supply no supplementary reviews. Empty histories produce an empty `runs` array and a CSV header.

When reproducing an early development build, keep its evidence file with the
matching code revision. For example, the eight banking reviews at `09d478a`
predate the required firm reference numbers. To migrate those reviews,
confirm each firm against the register and add its `register_id` first.
