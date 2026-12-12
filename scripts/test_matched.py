"""Exercise dated register comparisons using local commits and invented scores."""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest

from scripts.matched import build, git


def write(path, value):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(value), encoding="utf-8")


class MatchedTest(unittest.TestCase):
    def setUp(self):
        tmp = TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        self.raw = self.repo / "raw"
        self.site = self.repo / "site"
        git(self.repo, "init", "-q")
        self.index = {"schema_version": 1, "runs": []}

    def commit(self, *members):
        path = self.repo / "data/organisations/example.json"
        write(path, dict(sector="example", organisations=[
            dict(id=key, name=name, register=dict(identifier=source)) for key, name, source in members
        ]))
        git(self.repo, "add", "data/organisations")
        git(self.repo, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
            "commit", "--no-gpg-sign", "-q", "-m", "fixture")
        return git(self.repo, "rev-parse", "HEAD").decode().strip()

    def run_for(self, day, revision):
        date = "2026-01-" + day
        key = date + "T120000Z"
        write(self.raw / "2026" / f"{key}.run.json", dict(run_id=key, org_list_commit=revision))
        path = self.site / "data/runs" / f"{key}.json"
        # The replay has the later build's membership for both dates. Do not backfill B.
        orgs = [dict(id="a", sector="example", level=1, at_least=True),
                dict(id="b", sector="example", level=3, at_least=False),
                dict(id="c", sector="example", level=2, at_least=True),
                dict(id="d", sector="example", level=None, at_least=False)]
        write(path, dict(run_id=key, date=date, scan_org_list_commit=revision, organisations=orgs))
        self.index["runs"].append(dict(run_id=key, date=date, organisations=4, exact=1,
                                       minimum=2, unknown=1, level_2_or_higher=2))
        return path

    def report(self):
        write(self.site / "data/index.json", self.index)
        return build(self.raw, self.site, self.repo)

    def test_changes_exclude_new_ids_and_retain_removed_ids_as_unknown(self):
        common = [("c", "Third", "3"), ("d", "Fourth", "4")]
        first = self.commit(("a", "First", "1"), ("gone", "Removed", "5"), *common)
        last = self.commit(("a", "Renamed", "1"), ("b", "New", "2"), *common)
        self.run_for("01", first)
        self.run_for("02", last)
        self.index["org_list_commit"] = last
        report = self.report()
        self.assertEqual(report["registers"][first], ["a", "c", "d", "gone"])
        self.assertEqual(report["matched_ids"], ["a", "c", "d"])
        before, after = report["runs"]
        self.assertEqual(before["missing_ids"], ["gone"])
        self.assertEqual(before["added_ids"], [])
        self.assertEqual(after["added_ids"], ["b"])
        self.assertEqual(after["removed_ids"], ["gone"])
        self.assertEqual(after["missing_ids"], [])
        self.assertEqual(before["current"], dict(organisations=4, exact=0, minimum=2,
                                                  unknown=2, level_2_or_higher=1))
        self.assertEqual(after["current"], dict(organisations=4, exact=1, minimum=2,
                                                 unknown=1, level_2_or_higher=2))
        self.assertEqual(before["matched"], after["matched"])
        self.assertEqual(before["matched"], dict(organisations=3, exact=0, minimum=2,
                                                  unknown=1, level_2_or_higher=1))

    def test_temporary_removal_excludes_id_from_the_whole_comparison(self):
        original = self.commit(("a", "First", "1"), ("b", "Second", "2"))
        middle = self.commit(("a", "First", "1"))
        self.run_for("01", original)
        self.run_for("02", middle)
        self.run_for("03", original)
        report = self.report()
        self.assertEqual(report["matched_ids"], ["a"])
        self.assertEqual([r["current"]["level_2_or_higher"] for r in report["runs"]], [1, 0, 1])
        self.assertEqual([r["matched"]["level_2_or_higher"] for r in report["runs"]], [0, 0, 0])

    def test_identity_reuse_fails(self):
        self.run_for("01", self.commit(("a", "First", "1")))
        self.run_for("02", self.commit(("a", "Second", "2")))
        with self.assertRaisesRegex(ValueError, "identifier changed"):
            self.report()

    def test_duplicate_or_unpinned_membership_fails(self):
        self.run_for("01", self.commit(("a", "First", "1"), ("a", "Again", "2")))
        with self.assertRaisesRegex(ValueError, "duplicate ID"):
            self.report()
        write(self.raw / "2026/2026-01-01T120000Z.run.json",
              dict(run_id="2026-01-01T120000Z", org_list_commit="main"))
        with self.assertRaisesRegex(ValueError, "full register commit"):
            self.report()

    def test_index_and_replay_must_agree_with_metadata(self):
        path = self.run_for("01", self.commit(("a", "First", "1")))
        self.index["runs"][0]["unknown"] += 1
        with self.assertRaisesRegex(ValueError, "public index"):
            self.report()
        run = json.loads(path.read_bytes())
        run["organisations"][1]["id"] = "a"
        write(path, run)
        with self.assertRaisesRegex(ValueError, "duplicate result"):
            self.report()
        run["scan_org_list_commit"] = "0" * 40
        write(path, run)
        with self.assertRaisesRegex(ValueError, "provenance"):
            self.report()
        self.index["runs"].clear()
        with self.assertRaisesRegex(ValueError, "run histories"):
            self.report()

    def test_empty_history_has_no_denominator(self):
        self.assertEqual(self.report()["matched_ids"], [])
        self.assertEqual(self.report()["runs"], [])


if __name__ == "__main__":
    unittest.main()
