# Independent check of the first published scans

Comparison for [issue #6](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/6). The source is [run 2026-12-05T132543Z](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/blob/scan-results/data/raw/2026/2026-12-05T132543Z.jsonl), assessed with main at `6168788`. The scanner connected from GitHub Actions; the independent OpenSSL 3.5.9 checks were on 5 and 6 December from another network, sometimes to a different IP or IP version. Servers may also change between checks.

A positive X25519MLKEM768 handshake proves support at that address and time. A refusal or disconnect is not sufficient to prove that all hybrid groups are unsupported. The old scan lacks the two newer group probes added in #44, so current assessment returns unknown if its X25519 probe did not succeed. For HTTPS, Radar results are the group selected in its own handshake on 6 December. Radar does not perform SMTP STARTTLS and is not used for mail.

| Host | Tracker PQ | OpenSSL X25519MLKEM768 | Radar selected | Comparison |
|---|---|---|---|---|
| www.gov.uk | yes | accepted | X25519MLKEM768 | yes |
| www.barclays.co.uk | yes | accepted | X25519MLKEM768 | yes |
| app.starlingbank.com | yes | accepted | X25519MLKEM768 | yes |
| access.leedsbuildingsociety.co.uk | yes | accepted | X25519MLKEM768 | yes |
| account.mortgages.westbrom.co.uk | yes | accepted | X25519MLKEM768 | yes |
| alderhey.nhs.uk | yes | accepted | X25519MLKEM768 | yes |
| danskebank.co.uk | yes | accepted | X25519MLKEM768 | yes |
| ghc.nhs.uk | yes | accepted | X25519MLKEM768 | yes |
| beverleybs.co.uk | unknown | inconclusive; classical also failed | X25519 | not comparable: tracker unknown |
| bwc.nhs.uk | unknown | not completed; classical accepted | X25519 | not comparable: tracker unknown |
| royaldevon.nhs.uk | unknown | not completed; classical accepted | X25519 | not comparable: tracker unknown |
| beverleyonline.beverleybs.co.uk | unknown | not completed; classical accepted | X25519 | not comparable: tracker unknown |
| connect.dudleybuildingsocietyonline.co.uk | unknown | not completed; classical accepted | X25519 | not comparable: tracker unknown |
| www.gwh.nhs.uk | unknown | not completed; classical accepted | X25519 | not comparable: tracker unknown |
| www.salisbury.nhs.uk | unknown | not completed; classical accepted | X25519 | not comparable: tracker unknown |
| bedfordhospital-nhs-uk.mail.protection.outlook.com | unknown | inconclusive; classical also failed | not applicable (STARTTLS) | not comparable: tracker unknown |
| eu-smtp-inbound-1.mimecast.com | unknown | not completed; classical accepted | not applicable (STARTTLS) | not comparable: tracker unknown |
| d205489.a.ess.uk.barracudanetworks.com | unknown | inconclusive; classical also failed | not applicable (STARTTLS) | not comparable: tracker unknown |
| mail1.wsh.nhs.uk | unknown | not completed; classical accepted | not applicable (STARTTLS) | not comparable: tracker unknown |
| mail.nhs.uk | unknown | not completed; classical accepted | not applicable (STARTTLS) | not comparable: tracker unknown |

## DNS and HTTP checks

The recorded DNS answers and selected HTTP response headers are in [openssl-dns-http.json](openssl-dns-http.json). Resolver identity was removed; the result evidence and errors are retained. The [additional group handshakes](openssl-extra-groups.json) record SecP256r1MLKEM768 and SecP384r1MLKEM1024, including failures. No published scan records have been altered.

Fastly headers for www.gov.uk, an Akamai edgekey.net alias for Barclays, a cloudfront.net alias and Via header for Starling, and CF-Ray and server headers for Alder Hey support the tracker CDN classifications. The Dudley login has an AWS ELB alias and awselb response, supporting the tracker’s load-balancer classification. The Leeds login has an F5 ves.io alias and volt-adc response. [F5 documentation](https://docs.cloud.f5.com/docs-v2/web-app-and-api-protection/reference/tls-reference) says customers can select TLS security levels; this is consistent with configurable infrastructure, but does not prove the settings of this particular endpoint. For other own classifications, absent CDN markers do not independently prove ownership. Mail provider suffixes support the Microsoft 365, Mimecast and Barracuda labels but do not prove operational control of each particular server.

## Repeated unknowns

There are 37 hostnames present in both the 4 and 5 December scans whose X25519-only probe did not succeed. All 37 had successful baseline handshakes in both runs. Their current PQ assessment is unknown because the old schema contains neither of the two additional group probes, not because those hosts were unreachable. These observations do not establish a wrong hostname, so they do not justify list corrections. In the 5 December run mail.nhs.uk failed before TLS with a reverse-DNS rejection from the scan runner; the independent vantage reached STARTTLS. It appeared only in that run and is not a repeated-unknown finding.

## Certificates for #11

For five sampled web hosts, OpenSSL independently showed the same leaf key algorithm and size as the raw run: four RSA-2048 and one RSA-4096. Four leaf fingerprints matched; Danske Bank served a different certificate with the same subject, issuer, key type and size but a different issuance time and fingerprint. The reason for the difference is not established. The [certificate comparison output](certificate-comparison.json) preserves the five observed leaf details. These checks do not validate the full run’s certificate counts or certificate-chain uniqueness.

## Limits

Chrome DevTools Security on 6 December reported X25519MLKEM768 for www.gov.uk (QUIC), www.barclays.co.uk (TLS 1.3), and app.starlingbank.com (TLS 1.3), matching the positive scan and independent checks. For the other 12 HTTPS hosts, the browser presented certificates issued by a local TLS inspection service; its displayed connection was therefore to that service and cannot independently establish the remote server’s key exchange. Some hosts redirected. These browser observations are inconclusive and must not be compared as if they were direct server handshakes. A browser connection to Radar itself negotiated X25519MLKEM768, which checks only that browser-to-Radar connection. Several independent handshakes were inconclusive and the per-host provider classification cannot be proved solely by DNS and response headers. These limitations should not be converted into negative answers.
