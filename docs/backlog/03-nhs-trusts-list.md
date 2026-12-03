# Build the NHS trusts list from the NHS Organisation Data Service
labels: task, data

## Goal
`data/organisations/nhs-trusts.json` lists every active NHS trust in England, with its website taken from its official record.

## Context
- Source: NHS ODS ORD API. List active trusts with primary role RO197: `https://directory.spineservices.nhs.uk/ORD/2-0-0/organisations?PrimaryRoleId=RO197&Status=Active&Limit=1000`. Each organisation record (for example `.../organisations/R0A`) has a website under `Contacts` (type `http`). That record URL is the source for the website host.
- Websites in ODS are sometimes old (`http://`, `/pages/home.aspx`). Store only the host name. If the host no longer works, check the trust's current site, use that, and add a note.
- Consider adding a small importer command (for example `pqtracker import nhs`) that fetches ODS and writes candidate entries for review, so the list can be refreshed. Imported entries still need a person to check them before they're committed.
- Mail: most trusts use NHSmail (`nhs.net`) plus their own domain. List the trust's own domain if it has MX records and a public page shows addresses at it.

## Done when
- [ ] All active RO197 trusts are listed (about 200), with ODS codes as identifiers.
- [ ] The website host for each comes from ODS (or a noted correction).
- [ ] The importer is tested with a recorded ODS response, if built.
- [ ] `pqtracker validate` passes and CI is green.
