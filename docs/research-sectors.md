# Reading the sector comparisons

Start with how many organisations could be compared in each sector. A pair requires conclusive answers to two questions. Does the main website support a tested hybrid key exchange? Does any incoming mail server support one? A single positive mail result settles the second question. Ruling out mail support requires conclusive negatives across all listed mail services. Having no mail domain in scope and having inconclusive results are separate reasons for exclusion. With zero pairs, the share supporting both is undefined.

## A worked example

The following counts come from run `2026-12-13T191056Z` using the [13 December 2026 register and assessment rules](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/538e5018f0cdf1a23b505eb2cbd303ff24e4f1e4) and [saved observations](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/5577196dd60f95bc2319c1795a869a348a31be77/data/raw). Later builds replay history against the current register and rules, so the same run can yield different counts.

| Assessed sector | Registered | No mail in scope | Inconclusive | Pairs | Both | Website only | Mail only | Neither |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Banks and building societies | 151 | 151 | 0 | 0 | 0 | 0 | 0 | 0 |
| Central government departments | 34 | 0 | 5 | 29 | 9 | 20 | 0 | 0 |
| NHS trusts | 199 | 108 | 32 | 59 | 0 | 32 | 0 | 27 |
| Total | 384 | 259 | 37 | 88 | 9 | 52 | 0 | 27 |

The nine organisations with support on both services were all government departments. All 34 departments used the same main website, `www.gov.uk`. A single website observation therefore contributed to all 29 government pairs. The 151 banks and building societies contributed no pairs, even though 126 had a positive main website result. The combined result of 9 out of 88 describes a selected group drawn from just two sectors.

## How the sector definitions differ

Konstantinos Loizou and Essam Ghadafi at Newcastle University measured 4,665 organisations across ten sectors on 30 June 2026. Their [paper, sections 3.1 and 5.4 and table 1](https://arxiv.org/pdf/2608.02147), explains how they selected organisations and removed duplicate domains. They used primary Standard Industrial Classification (SIC) codes for commercial sectors and a minimum sector size of 50 for reporting. The tracker retains each assessed organisation, including those sharing a domain, and shows counts even for smaller sectors.

| [Tracker register](INDEX.md#scope-and-inclusion-review) | Related category in the paper | Why the samples differ |
| --- | --- | --- |
| Banks and building societies | Finance and Insurance | The tracker reviews firms from the Prudential Regulation Authority register. The paper used SIC divisions 64–66, which also cover insurance and other financial activities. |
| Central government departments | Government | The tracker uses a list of departments. The paper selected up to 500 distinct domains from the GOV.UK domain list. |
| English NHS trusts and foundation trusts | Healthcare | The tracker uses the NHS Organisation Data Service. The paper used FAME business records for human health activities (SIC 86) across the UK. |

These are thematic links only. The tracker keeps its own [sector identifiers](../internal/orgs/sectors.go) and makes no assumption that an organisation appears in both studies. Its [separate website visits](METHOD.md#daily-directory-visits) record what one connection negotiated. They cannot supply the corresponding mail measurements or targeted support tests and are excluded from these comparisons.

Use the counts to describe coverage and observed connections. Selection, missing mail coverage and shared providers can all affect differences between rows. The comparisons cannot rank whole industries, estimate UK adoption or establish who chose the encryption settings.
