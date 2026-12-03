# Set up a contact route and a responsible-disclosure stance
labels: task, governance

## Goal
Organisations and the public can reach the maintainer. The project states how it handles anything security-sensitive it notices.

## Context
- Corrections already go through the "Correction request" issue form. Some organisations won't want to post publicly, so they need a private route (an email address or GitHub private vulnerability reporting).
- The scanner only records public, externally visible configuration. Still, say what happens if a scan reveals something serious (for example an expired certificate on a login site).
- The User-Agent links to the repository, so its README must make the contact route easy to find.

## Done when
- [ ] `SECURITY.md` exists with a private contact route. GitHub private vulnerability reporting is enabled.
- [ ] README links to it from "Corrections".
- [ ] An opt-out and correction policy is written (what we change, what we never change, such as raw data).
