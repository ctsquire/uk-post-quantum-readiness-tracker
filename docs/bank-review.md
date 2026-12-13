# Review changes to banks and building societies

Run `go run ./cmd/pqtracker import banks` from the repository root. The
**Bank register review** GitHub Actions workflow also runs on the 8th of each
month and can be run manually once it is on the default branch. Open its job
summary and download the `bank-review` artifact for the full JSON report. The
command only reads the tracker data and prints findings.

The workflow uses one issue titled **Monthly PRA bank register review**. When
there are findings, open the linked run and use the report and source links in
the issue to triage each firm reference number. Record decisions, follow-ups
and evidence in comments. The workflow replaces the report between its hidden
markers and preserves comments and any issue text outside the markers.

Repeat reports update the open issue with the latest run and evidence. A
successful comparison with no actionable findings closes it. If a reviewer
closes the issue while findings are still present, the same findings leave it
closed. Changed findings, or findings that return after a clear comparison,
reopen the same issue. Leave the hidden markers in place so the workflow can
find it, even if its title changes.

If the comparison fails, check the failing step in Actions. The issue keeps
the previous successful report. After the source is available again, run
**Bank register review** on the default branch to refresh it.

The report lists the [PRA publications][pra] and their dates. It matches firms
by firm reference number (FRN) in the UK-incorporated bank and building-society
tables. It flags tracked FRNs absent from both tables, substantive name
differences, and untracked building societies. Other untracked banks require a
separate eligibility review because the PRA table includes wholesale banks.
If a source fails, is stale, or cannot be interpreted, the command fails
instead of treating the source as an empty list.

1. Check the FRN on the [FCA Financial Services Register][fca] for current
   permissions and trading names. A monthly list can lag, and absence from
   these UK tables is only a lead.
2. For possible changes in ownership or business transfers, check official
   firm and customer notices, court scheme documents where available, and
   the PRA's merger confirmation decisions for building societies. Record
   the issue, affected FRNs, next review date (UTC) and public links in
   [the transfer watch file](../data/bank-transfer-watch.json). The report
   surfaces an entry as due on and after that date, even when both FRNs are
   still present. Update the date if delayed and remove the entry when its
   review is resolved, with the outcome recorded on the issue.
3. Check that a transfer took effect and identify the products and brands it
   covered. A share purchase can leave the existing firm running the accounts.
   A transfer can cover only some accounts and leave both firms authorised.
   Check the official customer links and the operator of each affected
   endpoint. Put the sources for the transfer and host assignments in the
   tracker and PR, then validate the data and request an independent review.
4. Match each FRN in the UK-incorporated bank table to the organisation data
   or a [dated exclusion](bank-source-gaps.md). Investigate new or unmatched
   firms. Check individual offers on savings platforms as well as direct
   bank products. Record the issuer, customer eligibility and servicing route
   when any of them changes. Use the platform’s individual-client view to
   distinguish personal offers from business or charity deposits.

The PRA lists contain no ownership or endpoint assignments. The watch relies
on maintainers finding and recording official announcements. An empty report
therefore cannot rule out a transfer or an ownership change.

## Reviewing email evidence

The monthly comparison checks firms. Review email evidence separately when
a firm changes name, transfers accounts, updates its contact details or comes
up for review on the [paired coverage report](paired-coverage.md).

1. Match the [registered firm](../data/organisations/banks-and-building-societies.json)
   by legal name and FRN. Check [opt-outs](CORRECTIONS.md) and
   [reference-only entries](../internal/orgs/reference_only.json) first.
   Leave Monzo's reference-only mail entry in place. Only review additions
   for firms with no listed or reference-only mail.
2. Cite an official HTTPS page connecting an email contact to that firm
   and its role. A broker's support address may serve only the broker.
   Never infer a mail domain from the website or copy a parent's contact
   to its subsidiaries. A contact alone cannot establish exclusive use,
   control of encryption or measured protection.
3. Record one primary relationship per firm in the
   [evidence register](../data/organisations/evidence/mail.json).
   Use `organisation_specific` for a documented firm-specific email domain.
   Use `group` for group operation, `commercial` for an external hosting
   provider or `shared_national` for a national platform only when the
   source establishes that arrangement. Give the same service the same
   name across firms. Mark direct evidence `documented`. For indirect
   evidence use `unverified` and `indirect`, explaining the uncertainty.
   Leave missing evidence unlisted.
4. Record the organisation ID, source, actual review date and relationship
   without personal addresses. Recheck the citation after a transfer and
   remove unsupported claims. Run `make check` and ask an independent
   reviewer to verify the firm, attribution and exclusions in the pull
   request. Evidence review changes neither measurement scope nor scores.

[pra]: https://www.bankofengland.co.uk/prudential-regulation/authorisations/which-firms-does-the-pra-regulate
[fca]: https://register.fca.org.uk/
