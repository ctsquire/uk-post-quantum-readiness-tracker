# Security and responsible disclosure

## Reporting privately

Use [GitHub private vulnerability reporting](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/security/advisories/new) to contact the maintainer about a vulnerability or a sensitive correction or opt-out request. A GitHub account is needed. Do not post vulnerabilities, sensitive information or internal host names in a public issue. The maintainer aims to acknowledge reports within five working days and provide an update within ten working days; these are targets, not guarantees.

For non-sensitive mistakes, use the [public correction form](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/new?template=correction.yml). See the [corrections and opt-out policy](docs/CORRECTIONS.md).

## What we do with serious findings

The scanner makes ordinary connections to public services; it does not attempt to exploit weaknesses. If a scan appears to reveal a serious problem, such as an expired certificate on a login site, the maintainer should check the observation and seek a suitable private security contact for the affected organisation. Share only the details needed to investigate and allow the organisation time to respond before discussing the issue publicly. Do not publish extra sensitive details received in correspondence, including internal host names, credentials or personal information.

The published raw scan records are observations of public endpoints and are not silently edited. A certificate problem may already be visible in those records; this policy does not promise that existing public data can be made private. See the [limitations](docs/LIMITATIONS.md): a scan is not a security audit, and a failed check can have other causes.
