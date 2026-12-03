# Dashboard: per-organisation pages, history chart, CSV download
labels: task, dashboard

## Goal
Make the published site useful for journalists and researchers: one page per organisation showing its history, a chart of levels over time, and a CSV of the latest results.

## Context
- The site is built by `internal/dashboard` (Go `html/template`, no outside scripts). The colours for levels are a validated single-hue ordinal ramp, defined in `index.html.tmpl` (light and dark).
- History is already re-assessed from raw data on every build (`cmd/pqtracker build`).
- Keep "Unknown" visibly different from any level. Never colour-only: every mark needs a text label or tooltip.

## Done when
- [ ] `/org/<id>.html` exists for each organisation, with a table of every scan.
- [ ] A history chart of level counts per scan, with a table version.
- [ ] `/data/latest.csv` with one row per organisation and the separate coverage fields.
- [ ] Rendering tests cover the new pages, including HTML escaping.
