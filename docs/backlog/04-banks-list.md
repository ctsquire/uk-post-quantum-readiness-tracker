# Build the banks and building societies list
labels: task, data

## Goal
`data/organisations/banks-and-building-societies.json` covers UK-incorporated retail banks and all building societies (aiming for about 60 to keep the first scope near 300), each with website, online-banking login hosts and a source for each.

## Context
- Source lists: the PRA's monthly lists of banks and building societies (https://www.bankofengland.co.uk/prudential-regulation/authorisations/which-firms-does-the-pra-regulate). Use the firm reference number (FRN) as `register.identifier`, for example "FRN 106078" for Nationwide. FRNs can be checked on the FCA Financial Services Register.
- Selection rule (write it into the file's `description`): all building societies, plus UK-incorporated banks offering personal current or savings accounts. Exclude branches of overseas banks and wholesale-only banks.
- Online banking hosts usually come from the "Log in" link on the homepage. `pqtracker discover -host <website>` lists candidates. Check each by hand, and cite the homepage as the source.
- App-only banks (for example Monzo, Starling) have no web login. Say so in `notes`.

## Done when
- [ ] The selection rule is documented, and every firm that meets it is listed.
- [ ] Each has website and login hosts (where they exist) with sources.
- [ ] `pqtracker validate` passes and CI is green.
