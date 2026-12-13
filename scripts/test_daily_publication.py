"""Run the Pages build and verification sequence against a newer local inventory."""
import json
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from scripts import check_coverage, check_registers, check_replay, daily_membership as dm, matched

BANKS = "banks-and-building-societies"
GOV = "central-government"
DAY = "2026-12-01"


def write(path, doc):
    path.write_text(json.dumps(doc), encoding="utf8")


class DailyPublication(unittest.TestCase):
    def commit_inventory(self):
        matched.git(self.repo, "add", "data")
        matched.git(self.repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
                    "commit", "--no-gpg-sign", "-qm", "Inventory")
        return matched.git(self.repo, "rev-parse", "HEAD").decode().strip()

    def add(self, sector, ident, source):
        path = self.inventory / "organisations" / (sector + ".json")
        group = dm.load(path)
        row = group["organisations"][0]
        register = dict(row["register"], identifier=source)
        if sector == GOV:
            register["url"] = f"https://www.gov.uk/api/organisations/{source}"
        endpoint = dict(host=ident + ".example.test", role="website", source="https://example.test/")
        group["organisations"].append(dict(id=ident, name=ident, register=register, endpoints=[endpoint]))
        write(path, group)

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        self.inventory = self.repo / "data"
        self.site = self.repo / "site"
        self.raw = self.repo / "raw"
        matched.git(self.repo, "init", "-q")
        shutil.copytree(dm.ROOT / "data/organisations", self.inventory / "organisations")
        self.registration = self.inventory / "daily/participants.json"
        self.registration.parent.mkdir()
        write(self.registration, [])
        self.release = self.commit_inventory()
        shutil.copytree(dm.ROOT / "cmd/pqtracker/testdata/raw", self.raw)
        meta, = self.raw.rglob("*.run.json")
        write(meta, dict(dm.load(meta), org_list_commit=self.release))

    def test_new_assessments_and_rollback(self):
        self.add(BANKS, "new-bank", "FRN 9999999")
        self.add(GOV, "new-office", "new-office-slug")
        eligible = dict(sector=BANKS, id="100014", repository_id=17, evidence="https://example.test/")
        skipped = dict(eligible, id="9999999", repository_id=18)
        write(self.registration, [skipped, eligible])
        revision = self.commit_inventory()
        orgs = self.inventory / "organisations"
        subprocess.run(["go", "run", "./cmd/pqtracker", "build", "-orgs", orgs, "-raw", self.raw,
                        "-out", self.site, "-build-commit", self.release, "-org-commit", revision], check=True)
        check_replay.check(self.raw, self.site, register=orgs)
        check_coverage.check(self.site, self.inventory)
        matched.build(self.raw, self.site, self.repo)
        check_registers.check(self.site)
        payload = dict(schema_version=1, date=DAY, sector=BANKS, id="100014", observation="unknown")
        with patch.object(dm.participant_reports, "_read", return_value=json.dumps(payload).encode()) as fetch:
            report = dm.reconcile(self.site, self.inventory, online=True)
            fetch.assert_called_once_with(17)
        dm.render(self.site, report)
        self.assertEqual(dm.load(self.site / "data/daily.json"), report)
        self.assertEqual(report["unmatched_assessments"], ["new-bank", "new-office"])
        self.assertEqual(report["distinct_assessments"], len(check_coverage.assessments(dm.ROOT / "data")))
        self.assertEqual(len(report["sectors"]), 15)
        banks = report["sectors"][BANKS]
        self.assertEqual(banks["skipped_participants"], ["9999999"])
        result, = banks["participant_reports"]
        self.assertEqual((result["id"], result["status"]), ("100014", "unknown"))
        page = (self.site / "registers.html").read_text(encoding="utf8")
        self.assertIn("Registrations skipped because the ID is outside this list · 1", page)
        self.assertIn("2 published assessment records", page)

        # A registration outside the release is still subject to every config check.
        with patch.object(dm.participant_reports, "_read") as fetch:
            for invalid in (dict(skipped, repository_id=17), dict(skipped, evidence="http://example.test/"),
                            dict(skipped, sector="unknown"), dict(skipped, id="bad id")):
                write(self.registration, [eligible, invalid])
                with self.subTest(invalid=invalid), self.assertRaises(ValueError):
                    dm.reconcile(self.site, self.inventory, online=True)
            fetch.assert_not_called()

        # Withdrawal on main takes effect even when the older site had a report.
        write(self.registration, [skipped])
        with patch.object(dm.participant_reports, "_read") as fetch:
            withdrawn = dm.reconcile(self.site, self.inventory, online=True)
            fetch.assert_not_called()
        self.assertEqual(withdrawn["sectors"][BANKS]["participant_reports"], [])

        # Only the exact selected population can explain the new results.
        latest = self.site / "data/latest.json"
        run = dm.load(latest)
        bank, = [r for r in run["organisations"] if r["id"] == "new-bank"]
        others = [r for r in run["organisations"] if r != bank]
        for extra in ([], [bank, bank], [dict(bank, id="substitute")], [dict(bank, sector=GOV)]):
            write(latest, dict(run, organisations=others + extra))
            with self.assertRaisesRegex(ValueError, "assessment result|assessment sector"):
                check_coverage.check(self.site, self.inventory)

    def test_additions_cannot_mask_bad_inventory(self):
        self.add(GOV, "new-office", "new-office-slug")
        path = self.inventory / "organisations/central-government.json"
        group = dm.load(path)
        rows = group["organisations"]
        first, new = rows[0], rows[-1]
        for replacement in (
            rows[1:],  # A new assessment cannot replace a released one.
            rows + [new],
            rows + [dict(new, id="another-office")],
            [dict(first, register=rows[1]["register"]), dict(rows[1], register=first["register"]), *rows[2:]],
            rows[:-1] + [dict(new, register=dict(new["register"], url=first["register"]["url"]))],
            rows[:-1] + [dict(new, register=dict(new["register"], identifier="bad slug",
                                                 url="https://www.gov.uk/api/organisations/bad slug"))],
        ):
            write(path, dict(group, organisations=replacement))
            with self.assertRaises(ValueError):
                check_coverage.inventories(self.inventory)

    def test_missing_or_conflicting_released_decision(self):
        released = {"cabinet-office": (GOV, "cabinet-office")}
        path = self.repo / "registers/central-government/decisions.csv"
        path.parent.mkdir(parents=True)
        for rows, error in (("", "missing released decision"),
                            ("cabinet-office,content-id,another-office\n", "conflicting government link")):
            path.write_text("slug,content_id,tracker_id\n" + rows, encoding="utf8")
            with patch.object(dm, "ROOT", self.repo), self.assertRaisesRegex(ValueError, error):
                dm.assessment_keys(released, released)

    def test_coverage_requires_every_released_link_once(self):
        # Mutate the embedded source and the public copy together so the snapshot
        # comparison alone cannot detect the mistake. All fixture banks are unknown.
        subprocess.run(["go", "run", "./cmd/pqtracker", "build", "-raw", self.raw,
                        "-out", self.site], check=True)
        shutil.copytree(dm.ROOT / "data/coverage", self.inventory / "coverage")
        frozen = self.inventory / "coverage/banks.json"
        public = self.site / "data/coverage.json"
        source, report = dm.load(frozen), dm.load(public)
        cohort, = source["cohorts"]
        published, = [c for c in report["cohorts"] if c["sector"] == BANKS]
        rows = cohort["members"]
        first, second = rows[:2]
        with patch.object(check_coverage, "RELEASE", self.inventory):
            for replacement, delta, error in (
                (rows[1:], -1, "missing tracker membership"),
                ([dict(first, tracker_id=second["tracker_id"]), *rows[1:]], 0, "incorrect assessment link"),
                ([dict(first, tracker_id=second["tracker_id"]), dict(second, tracker_id=first["tracker_id"]),
                  *rows[2:]], 0, "incorrect assessment link"),
            ):
                cohort["members"] = published["members"] = replacement
                for key in ("included", "assessed", "eligible", "unknown"):
                    published[key] += delta
                write(frozen, source)
                write(public, report)
                with self.assertRaisesRegex(ValueError, error):
                    check_coverage.check(self.site, self.inventory)
                for key in ("included", "assessed", "eligible", "unknown"):
                    published[key] -= delta
