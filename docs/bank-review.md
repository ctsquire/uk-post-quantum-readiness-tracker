# Review changes to banks and building societies

Run `go run ./cmd/pqtracker import banks` from the repository root. The
**Bank register review** GitHub Actions workflow also runs on the 8th of each
month and can be run manually once it is on the default branch. Open its job
summary and download the `bank-review` artifact for the full JSON report. The
command only reads the tracker data and prints findings.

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

[pra]: https://www.bankofengland.co.uk/prudential-regulation/authorisations/which-firms-does-the-pra-regulate
[fca]: https://register.fca.org.uk/
