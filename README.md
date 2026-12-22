# UK Post-Quantum Readiness Tracker

[Track post-quantum TLS adoption in the UK](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/) with daily checks of public websites and incoming email where listed. The tracker assesses three sectors and records separate, unscored website visits in twelve more.

[UK banks and building societies](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/sector/banks-and-building-societies.html) · [NHS trusts](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/sector/nhs-trusts.html) · [Central government](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/sector/central-government.html)

[Compare organisations](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/compare.html) · [National time series](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/index.json) · [Sector data](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/data/directory.json) · [Methodology review and data guide](docs/INDEX.md)

**[Open the live dashboard](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/)** to look up an organisation, see which connections were measured and follow its results over time.

[Research](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/research.html) compares main websites and incoming email, tracks changes on the same hosts and shows how much support depends on shared providers. The [research guide](docs/RESEARCH.md) explains the samples, methods and downloadable data.

The [paired coverage report](docs/paired-coverage.md) tracks how many organisations have conclusive results for both services. The [expanded comparison](docs/paired-coverage.md#expanded-comparison) requires separate authorisation and matching records from the same run to add a pair. It leaves the baseline and collection scope unchanged. See [why 37 comparisons were inconclusive on 13 December 2026](docs/mail-inconclusive.md).

**How long does UK data need protecting?** This tracker checks which public connections are already quantum-safe. A sister project, [Quantum Reality Checks](https://github.com/ctsquire/quantum-reality-checks/blob/main/experiments/uk-quantum-safe/README.md), estimates when different kinds of UK records need protecting, from how long they are kept and when experts think a code-breaking quantum computer could arrive.

[Explore 15 sectors](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/#sectors) or [search by organisation, group or registration number](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/#directory). Three sectors have organisation-level assessments. The separate daily website sample covers [36 English metropolitan district councils](docs/councils.md) and two examples in each of eleven other sectors. These connection results appear separately from readiness scores and totals.

The results describe the public connection. For example, a successful handshake at a content delivery network tells us how the connection to that provider is protected. The onward connection to the organisation’s own systems is outside the measurement.

[Organisation register](data/organisations/) · [How the levels work](docs/METHOD.md) · [Measurement limits](docs/LIMITATIONS.md) · [Corrections and opt-outs](docs/CORRECTIONS.md)

<details>
<summary>Background and what the tracker measures</summary>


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

1. **Who handles the connection.** We use DNS, network records and web response headers to recognise CDNs and hosted platforms. A public source can document who controls an endpoint's encryption settings.
2. **Coverage beyond the homepage.** This includes login and online-banking sites, published APIs (addresses other software connects to) and inbound mail servers. Email is checked using STARTTLS, the command mail servers use to switch an ordinary connection to an encrypted one. Email lags badly.
3. **Foundations.** Does each server support TLS 1.3, the current version of the protocol that secures web connections and the only one that supports post-quantum key exchange? Does it still accept TLS 1.0 or 1.1, which were retired years ago? Does it insist on forward secrecy, which means a stolen server key can't unlock recordings of past traffic?
4. **Certificates.** A certificate is the digital ID a server shows to prove who it is. We record what kind of key it uses (for example RSA-2048 or ECDSA P-256) and whether any post-quantum certificate is in use. Today almost none are, anywhere.

</details>

<details>
<summary>Readiness levels and evidence</summary>

## Readiness levels

Each organisation gets one of five levels. Each level requires every level below it.

| Level | Name | What it means |
|---|---|---|
| 0 | Outdated encryption | Some address we check still accepts TLS 1.0/1.1, or doesn't support TLS 1.3. |
| 1 | Modern, not quantum-safe | Every address uses modern TLS, but the main website doesn't accept post-quantum key exchange. |
| 2 | Quantum-safe main website | The main website accepts it. Where a shared platform such as www.gov.uk serves the website, the result describes that platform. |
| 3 | Quantum-safe under documented organisational control | At least one web address accepts it and has a public source documenting control of its encryption settings by the organisation or its corporate group. Recognised CDN and hosted-platform endpoints, shared addresses and addresses with a named third-party operator are excluded. |
| 4 | Quantum-safe everywhere we check | Every website, login, API and mail server [in scope](docs/METHOD.md#1-what-we-connect-to) accepts it. |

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

</details>

<details>
<summary>Run the tracker, reproduce the research or contribute</summary>

## Running it yourself

To run the tracker, install [Go](https://go.dev/dl/) 1.26 or later. The minimum Go version is set in [go.mod](go.mod). The tracker uses the Go standard library for hybrid post-quantum key exchange.

```sh
go run ./cmd/pqtracker validate          # check the organisation list
go run ./cmd/pqtracker scan -only hm-revenue-customs -dry-run   # scan one organisation, print results
go run ./cmd/pqtracker scan              # full scan, writes data/raw/<year>/<run>.jsonl
go run ./cmd/pqtracker build             # assess every stored scan and build site/index.html
go run ./cmd/pqtracker port25            # can this machine reach mail servers on port 25?
go run ./cmd/pqtracker discover -host www.example.co.uk   # suggest login/API hosts to review
```

`make check` runs formatting, vet, lint and the tests, the same as CI.

### Preview the dashboard offline

Run `go run ./cmd/pqtracker build -raw cmd/pqtracker/testdata/raw -out preview` to build the sample dashboard from stored results. Open `preview/index.html` in a browser. Keep the full directory together when copying it. Navigation, search, charts and comparison work offline. Links to external sources need an internet connection.

Use **Ctrl K** or **⌘ K** on the overview to look up an organisation. Focus the trend chart and use the arrow keys to move between scans. The breakdown groups minimum levels by the lowest confirmed level and includes unassigned organisations in the denominator. Website visits in additional sectors remain unscored.

The build bundles the [Inter typeface](https://github.com/google/fonts/tree/main/ofl/inter) with its [SIL Open Font License](internal/dashboard/ui/inter-license.txt).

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

## Certificate key research

The [certificate key research page](https://ctsquire.github.io/uk-post-quantum-readiness-tracker/quantum.html) presents estimates of the qubits and time needed to break the certificate key types observed by the tracker under different hardware assumptions. The [research folder](research/) contains the estimates, inputs and instructions for reproducing them.

## Reviewing the organisation register

To review the NHS trust list against the NHS Organisation Data Service (ODS), run
`go run ./cmd/pqtracker import nhs` from the repository root. It fetches each
record in turn and prints JSON with new candidate entries, listed trusts that
have ended, and website differences. A blank ODS website means no website was
listed. Review the candidates and sources by hand; the command does not edit the
curated list. It also fetches listed trusts absent from the ODS search so their
closure can be checked.

The [monthly NHS discovery workflow](data/nhs-discovery/README.md) opens one
issue per new ODS code. The monthly Codex review researches each case and
prepares a sourced decision and any proposed register change.

Run `go run ./cmd/pqtracker import banks` to compare the bank list with the
latest Prudential Regulation Authority (PRA) lists and see which announced
transfers are due for review. The monthly Actions run publishes the same
report. See [how to review the findings](docs/bank-review.md).

</details>

## Licence

Code: MIT ([LICENSE](LICENSE)). Data in `data/`: [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).
