# Corrections and opt-outs

Anyone can request a correction to the organisations or public addresses we check using the [public correction form](https://github.com/ctsquire/uk-post-quantum-readiness-tracker/issues/new?template=correction.yml). Please include the organisation, the entry in question and a public source supporting the correction. Do not put sensitive information, internal host names, credentials or personal information in a public issue. The [security policy](../SECURITY.md) explains the current position on private reporting.

An organisation may ask for an address or organisation to be removed from future scans. The maintainer will review the request and may ask for enough information to verify it. If accepted, the organisation list will be updated so that future scans omit the relevant entry. A shared address may still be scanned for another listed organisation; the maintainer will explain the outcome.

For a directory website, remove the entry from `internal/dashboard/directory.json` and promote a release containing the change. The daily workflow uses the directory embedded in the promoted release. Updating the scored register alone leaves directory visits unchanged.

When removing a whole NHS trust from future scans, record its ODS code as
`excluded` in the [discovery decisions](../data/nhs-discovery/README.md) in the
same change. This prevents the monthly register check from proposing it again.
For an address removed from a listed trust, discovery already skips its ODS code.

The maintainer aims to acknowledge requests within five working days and provide an update within ten working days, even if review takes longer. These are targets, not a guarantee of immediate action or removal.

Corrections change the curated organisation list or the assessment rules, not historical raw scan results. If an observation looks wrong, we can investigate and re-scan; old and new observations remain available. Assessments of historical results can change when the rules or list change. Removing an entry from future scans does not erase results or copies already published.

We do not publish sensitive details sent to us in confidence, including internal host names, credentials and personal information. Publicly submitted issues and previously published scan records remain public, so do not include confidential material in a public request.
