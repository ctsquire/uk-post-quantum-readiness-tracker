"""Exercise the generated history page with Chrome and Playwright."""

import json
from pathlib import Path
import subprocess
import tempfile

from playwright.sync_api import expect, sync_playwright


HOST = "applications-and-accounts.education-services.example.test"
SOURCE = "https://operator.example.test/services"
DATES = ("2026-12-01", "2026-12-02")


def build_fixture(root):
    orgs = root / "orgs"
    raw = root / "raw" / "2026"
    orgs.mkdir()
    raw.mkdir(parents=True)
    org = {
        "id": "example", "name": "Example department",
        "register": {"name": "Example register", "identifier": "example",
                     "url": "https://example.test", "checked": DATES[0]},
        "endpoints": [{"host": HOST, "role": "website", "source": "https://example.test",
                       "operator": "Example operator", "operator_source": SOURCE}],
    }
    (orgs / "example.json").write_text(json.dumps({
        "sector": "central-government", "organisations": [org],
    }))
    for date in DATES:
        run_id = date + "T030000Z"
        run = {"schema": 2, "run_id": run_id, "started_at": date + "T03:00:00Z",
               "finished_at": date + "T03:00:01Z", "vantage": "Fixture runner", "endpoints": 1}
        record = {"schema": 2, "run_id": run_id, "org_ids": ["example"], "host": HOST,
                  "role": "website", "port": 443, "started_at": run["started_at"],
                  "network": {"asn": 13335}, "probes": [
                      {"name": "baseline", "outcome": "accepted", "version": "TLS 1.3"},
                  ]}
        (raw / (run_id + ".run.json")).write_text(json.dumps(run))
        (raw / (run_id + ".jsonl")).write_text(json.dumps(record) + "\n")
    subprocess.run(["go", "run", "./cmd/pqtracker", "build", "-orgs", orgs,
                    "-raw", raw.parent, "-out", root / "site"], check=True)
    return root / "site/org/example.html"


def check_width(page, path, width):
    page.set_viewport_size({"width": width, "height": 800})
    page.goto(path.as_uri())
    assert page.evaluate("document.documentElement.scrollWidth") == width
    expect(page.get_by_role("table")).to_have_count(1)
    back = page.get_by_role("link", name="All organisations", exact=True)
    back.focus()
    page.keyboard.press("Tab")
    compare = page.locator('main a[href="../compare.html#org=example"]')
    expect(compare).to_be_focused()
    # The previous scan link precedes the latest evidence region.
    page.keyboard.press("Tab")
    expect(page.locator('main a[href="#history"]')).to_be_focused()

    summary = page.locator("details.profile-past > summary")
    for index, date in enumerate(reversed(DATES)):
        if index:
            page.keyboard.press("Tab")
            expect(summary).to_be_focused()
            page.keyboard.press("Enter")
            expect(page.get_by_role("table")).to_have_count(2)
        section = page.locator("section").filter(has=page.get_by_role("heading", name="Scan on " + date))
        run_id = date + "T030000Z"
        expect(section.locator("header")).to_contain_text(run_id + " · Fixture runner")
        labels = section.locator("h2, header p, header li")
        assert section.locator(".lv").inner_text() and section.get_by_role("listitem").count()
        positions = "els => els.map(el => el.getBoundingClientRect().left)"
        before = labels.evaluate_all(positions)

        region = section.get_by_role("region", name="Addresses checked in scan " + run_id)
        page.keyboard.press("Tab")
        expect(region).to_be_focused()
        expect(region.get_by_role("cell", name=HOST + " (run by Example operator)", exact=True)).to_be_visible()
        cert = region.get_by_role("columnheader", name="Certificate", exact=True)
        expect(cert).to_have_count(1)
        overflows = region.evaluate("el => el.scrollWidth > el.clientWidth")
        if width <= 768:
            assert not overflows
            # The technical table becomes stacked labelled cards on small screens.
            cert = region.locator(".field-label", has_text="Certificate")
            expect(cert).to_be_visible()
            assert region.locator("tbody tr").first.evaluate("el => getComputedStyle(el).display") == "grid"
        if width == 800:
            assert overflows
        if overflows:
            # Drive the native scroller through its focused keyboard interface.
            for _ in range(60):
                page.keyboard.press("ArrowRight")
                if region.evaluate("el => el.scrollLeft + el.clientWidth >= el.scrollWidth - 1"):
                    break
            assert region.evaluate("el => el.scrollLeft > 0")
        bounds = region.bounding_box()
        column = cert.bounding_box()
        assert bounds["x"] <= column["x"]
        assert column["x"] + column["width"] <= bounds["x"] + bounds["width"] + 1
        expect(region.get_by_text("Passed certificate validation: Unknown", exact=False)).to_be_visible()
        assert labels.evaluate_all(positions) == before

        page.keyboard.press("Tab")
        source = region.get_by_role("link", name="Source for third-party operator")
        expect(source).to_be_focused()
        expect(source).to_have_attribute("href", SOURCE)
        expect(region.get_by_role("cell", name="cdn: Cloudflare", exact=False)).to_contain_text("13335")
        assert page.evaluate("window.scrollX") == 0
        assert labels.evaluate_all(positions) == before
    summary.focus()
    page.keyboard.press("Space")
    expect(page.get_by_role("table")).to_have_count(1)
    compare.press("Enter")
    expect(page.locator('#selection [data-id="example"]')).to_be_visible()
    print(f"{width}px: both scan summaries held position and all evidence was reachable")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp, sync_playwright() as playwright:
        path = build_fixture(Path(tmp))
        browser = playwright.chromium.launch(channel="chrome", args=["--disable-smooth-scrolling"])
        for width in (320, 390, 721, 768, 800, 1440):
            page = browser.new_page()
            check_width(page, path, width)
            page.close()
        browser.close()
