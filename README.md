# UK post-quantum readiness tracker

A public, daily check of how far UK banks and building societies, central government departments and NHS trusts have moved to encryption that will stay safe once large quantum computers exist. The aim is to measure this honestly, without overstating it.

**Status:** early. The scanner, the readiness levels, the dashboard and the automation work and are tested. The organisation list is a small checked sample of six organisations while the full list of about 300 is built ([issues #3–#5](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues)).

---

## Why this exists

Almost everything sent over the internet is protected by encryption. The kind used today to set up secure connections relies on maths problems that a large enough quantum computer could solve. That machine doesn't exist yet. But anyone recording encrypted traffic today could decrypt it once one does. This is called "harvest now, decrypt later".

The fix is **post-quantum cryptography**: newer methods designed to resist both ordinary and quantum computers. In 2024 the US standards body NIST published the first of these as official standards.

The pressure to move has risen sharply:

- On **2 December 2026**, the US National Security Agency (NSA), the Cybersecurity and Infrastructure Security Agency (CISA) and the Office of the National Cyber Director (ONCD) issued guidance urging faster migration. The NSA told owners of national security systems to "immediately accelerate" the move, citing discoveries by AI companies that affect some cryptography in use today. The joint statement added that these do not present an immediate and widespread threat.
- The same day, **Amazon, Anthropic, Apple, Cloudflare, Google, Microsoft, OpenAI and Oracle** published a [joint statement](https://openai.com/index/joint-statement-post-quantum-cryptography/) supporting that guidance. They urged organisations to adopt NIST's post-quantum standards as soon as possible.
- In the UK, the National Cyber Security Centre (NCSC) has set [target dates](https://www.ncsc.gov.uk/guidance/pqc-migration-timelines): plan by 2028, complete the highest-priority work by 2031, and finish migrating by 2035.

This project shows where key UK organisations actually stand.

## The trap this project avoids

The simple way to build a tracker is to connect to each organisation's homepage and ask: "will you use post-quantum encryption with me?" Today many sites will say yes. That answer is misleading.

Most large websites sit behind a **content delivery network (CDN)**: a company such as Cloudflare, Akamai or Fastly that runs servers around the world, receives visitors' connections, and passes requests on to the organisation's own servers. Cloudflare has switched post-quantum encryption on for every site it serves. So a homepage can look quantum-safe even though the organisation has done nothing. Meanwhile its own servers, online banking, APIs and email may not be protected at all.

Cloudflare's own [measurements](https://radar.cloudflare.com/post-quantum) show this gap. Post-quantum support on the servers that sit behind its network is far lower than on its own edge.

So this tracker keeps four things **separate**, and never adds them up into one percentage:

1. **Who handles the connection.** Is it a CDN or cloud provider, or the organisation's own servers? We work this out from who owns the network address (the "autonomous system number", or ASN, a network operator's public ID) and from the labels CDNs add to web responses.
2. **Coverage beyond the homepage.** This includes login and online-banking sites, published APIs (addresses other software connects to) and inbound mail servers. Email is checked using STARTTLS, the command mail servers use to switch an ordinary connection to an encrypted one. Email lags badly.
3. **Foundations.** Does each server support TLS 1.3, the current version of the protocol that secures web connections and the only one that supports post-quantum key exchange? Does it still accept TLS 1.0 or 1.1, which were retired years ago? Does it insist on forward secrecy, which means a stolen server key can't unlock recordings of past traffic?
4. **Certificates.** A certificate is the digital ID a server shows to prove who it is. We record what kind of key it uses (for example RSA-2048 or ECDSA P-256) and whether any post-quantum certificate is in use. Today almost none are, anywhere.

## Readiness levels

Each organisation gets one of five levels. Each level requires every level below it.

| Level | Name | What it means |
|---|---|---|
| 0 | Outdated encryption | Some address we check still accepts TLS 1.0/1.1, or doesn't support TLS 1.3. |
| 1 | Modern, not quantum-safe | Every address uses modern TLS, but the main website doesn't accept post-quantum key exchange. |
| 2 | Quantum-safe only via a CDN | The main website accepts it, but only where a CDN handles the connection. If the main website is a shared platform, such as www.gov.uk for government departments, this describes that platform rather than the organisation. |
| 3 | Quantum-safe on its own servers | At least one address the organisation runs itself accepts it. Addresses behind a CDN, on a hosted platform, run by another organisation, or shared with other organisations on our list (such as www.gov.uk) don't count. An address run by the organisation's own corporate group does count. |
| 4 | Quantum-safe everywhere we check | Every listed website, login, API and mail server accepts it. |

"Key exchange" is how the two ends of a connection agree a secret key. Post-quantum key exchange is what defends against "harvest now, decrypt later". We test **X25519MLKEM768**, **SecP256r1MLKEM768** and **SecP384r1MLKEM1024**. "Hybrid" means it combines a classic method (X25519) with the new NIST standard (ML-KEM), so it is at least as strong as either.

Two rules keep the levels honest:

- **"Unknown" is never "not ready".** If a connection timed out or failed, the result is Unknown. If we couldn't check a level, the organisation is shown as "at least" the level below, for example "≥ 2". If we couldn't even check level 1, no level is given.
- **No credit for someone else's work.** A shared platform such as GOV.UK, run by the Government Digital Service for every department, or a hosted sign-in platform, can switch post-quantum on for all its customers at once. That protects visitors, so it counts towards "everywhere we check", but it never counts as an organisation's own servers.
- **The level never hides the detail.** The website, login, API, email, foundations and certificate results are shown separately next to it.

The exact rules are in [docs/METHOD.md](docs/METHOD.md).

## Data quality rules

- **A curated, version-controlled list.** Every organisation names the official register it came from: the [GOV.UK organisations API](https://www.gov.uk/api/organisations), the NHS [Organisation Data Service](https://digital.nhs.uk/services/organisation-data-service), or the Bank of England's [lists of banks and building societies](https://www.bankofengland.co.uk/prudential-regulation/authorisations/which-firms-does-the-pra-regulate). Every address we check names the public page that shows it belongs to that organisation. The list is checked automatically, and a missing source stops the scan.
- **Raw results first.** Each scan stores what was actually observed (DNS answers, network owner, selected response headers, the outcome of every connection attempt) on the [`scan-results` branch](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/scan-results/data/raw), kept apart from the code so the main branch stays small. Levels are derived from that raw data, so when the rules improve, the whole history is recomputed rather than mixed.
- **Repeated over time.** Scans run daily, and the dashboard shows the history.
- **Polite connections only.** Every connection is an ordinary one of the kind a browser or mail server makes. We limit how many hosts we contact at once and pause between connections to the same host. The scanner identifies itself and links back here.
- **Open about limits.** See [docs/LIMITATIONS.md](docs/LIMITATIONS.md).
- **Corrections.** Anyone can [request a correction](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/new?template=correction.yml). Read the [corrections and opt-out policy](docs/CORRECTIONS.md) and the [security and disclosure policy](SECURITY.md) before sharing sensitive information.

## Running it yourself

You need [Go](https://go.dev/dl/) 1.24 or later. Go 1.24 added the hybrid post-quantum key exchange to its built-in encryption library, so no other software is needed.

```sh
go run ./cmd/pqtracker validate          # check the organisation list
go run ./cmd/pqtracker scan -only hm-revenue-customs -dry-run   # scan one organisation, print results
go run ./cmd/pqtracker scan              # full scan, writes data/raw/<year>/<run>.jsonl
go run ./cmd/pqtracker build             # assess every stored scan and build site/index.html
go run ./cmd/pqtracker port25            # can this machine reach mail servers on port 25?
go run ./cmd/pqtracker discover -host www.example.co.uk   # suggest login/API hosts to review
```

`make check` runs formatting, vet, lint and the tests, the same as CI.

## Project layout

```
cmd/pqtracker/        command-line tool
internal/probe/       individual connection tests (TLS, SMTP STARTTLS, HTTP headers, certificates)
internal/netinfo/     DNS and network-owner lookups
internal/scan/        runs the probes politely; reads and writes raw results
internal/assess/      turns raw results into levels; never touches the network
internal/dashboard/   builds the static website
data/organisations/   the curated list, one file per sector
data/raw/             local scan output (published runs live on the scan-results branch)
docs/                 method and limitations
```

## How work is organised

All work is tracked as [GitHub issues](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues). Each issue is self-contained (why, what to do, what "done" means, and what it depends on), so one person or one fresh Claude chat can pick it up and finish it without the history of other conversations. Every pull request is reviewed by someone who didn't write it. See [CONTRIBUTING.md](CONTRIBUTING.md).

## Possible later phase

Use the Q# resource estimator (part of Microsoft's Quantum Development Kit) to estimate how large a quantum computer would need to be to break the certificate key types the scanner finds (for example RSA-2048 against ECDSA P-256), under different hardware assumptions. This would link the measurements to the question "how long have we got?". Tracked in [issue #11](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/11).

To review the NHS trust list against the NHS Organisation Data Service (ODS), run
`go run ./cmd/pqtracker import nhs` from the repository root. It fetches each
record in turn and prints JSON with new candidate entries, listed trusts that
have ended, and website differences. A blank ODS website means no website was
listed. Review the candidates and sources by hand; the command does not edit the
curated list. It also fetches listed trusts absent from the ODS search so their
closure can be checked.

Run `go run ./cmd/pqtracker import banks` to compare the bank list with the
latest Prudential Regulation Authority (PRA) lists and see which announced
transfers are due for review. The monthly Actions run publishes the same
report. See [how to review the findings](docs/bank-review.md).

## Licence

Code: MIT ([LICENSE](LICENSE)). Data in `data/`: [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
