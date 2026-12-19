import json
from pathlib import Path
import tempfile
import unittest

from scripts import enrolment_guard as guard


def entry(n, source=None, sector="education"):
    return {"sector": sector, "key": f"ukprn:{10000000 + n}", "name": f"College {n}",
            "source": source or f"https://college{n}.ac.uk/", "evidence": "https://www.wikidata.org/wiki/Q1",
            "checked": "2026-12-13"}


class GuardTest(unittest.TestCase):
    def run_guard(self, old, new, *extra):
        with tempfile.TemporaryDirectory() as d:
            o, n, r = Path(d, "old.json"), Path(d, "new.json"), Path(d, "report.md")
            o.write_text(json.dumps(old)), n.write_text(json.dumps(new))
            code = guard.main([str(o), str(n), "--report", str(r), *extra])
            return code, r.read_text(encoding="utf8")

    def test_compare_classifies_by_sector_and_key(self):
        old = [entry(1), entry(2), entry(3)]
        new = [entry(1), entry(2, "https://new.example.ac.uk/"), entry(4), entry(1, sector="local-government")]
        added, removed, changed = guard.compare(old, new)
        self.assertEqual(added, [("education", "ukprn:10000004"), ("local-government", "ukprn:10000001")])
        self.assertEqual(removed, [("education", "ukprn:10000003")])
        self.assertEqual(changed, [("education", "ukprn:10000002")])

    def test_allowance_uses_larger_of_floor_and_fraction(self):
        self.assertEqual(guard.allowance(100), 25)
        self.assertEqual(guard.allowance(991), 99)
        self.assertEqual(guard.allowance(0), 25)

    def test_quiet_refresh_and_additions_pass(self):
        old = [entry(i) for i in range(300)]
        code, text = self.run_guard(old, old + [entry(i) for i in range(300, 900)])
        self.assertEqual(code, 0)
        self.assertIn("600 added, 0 removed", text)

    def test_removals_within_allowance_pass(self):
        old = [entry(i) for i in range(300)]
        self.assertEqual(self.run_guard(old, old[30:])[0], 0)  # 30 of 300 = 10%

    def test_mass_removal_fails(self):
        old = [entry(i) for i in range(300)]
        code, text = self.run_guard(old, old[31:])
        self.assertEqual(code, 1)
        self.assertIn("31 removed", text)

    def test_github_output_only_marks_a_confirmed_limit_breach(self):
        old = [entry(i) for i in range(26)]
        with tempfile.TemporaryDirectory() as d:
            output = Path(d, "output")
            output.write_text("existing=value\n")
            args = ("--github-output", str(output))
            with self.assertRaises(SystemExit):
                self.run_guard(old, [entry(1), entry(1)], *args)
            self.assertEqual(output.read_text(), "existing=value\n")
            self.assertEqual(self.run_guard(old, old[25:], *args)[0], 0)
            self.assertEqual(output.read_text(), "existing=value\n")
            self.assertEqual(self.run_guard(old, [], *args)[0], 1)
            self.assertEqual(output.read_text(), "existing=value\nlimit_exceeded=true\n")

    def test_removed_and_changed_count_together(self):
        old = [entry(i) for i in range(300)]
        new = old[16:] + [entry(i, f"https://moved{i}.example/") for i in range(15)]
        code, _ = self.run_guard(old, new)  # 1 removed + 15 changed = 16, allowance 30
        self.assertEqual(code, 0)
        code, _ = self.run_guard(old, new, "--max-fraction", "0.05", "--min-allowance", "0")  # allowance 15
        self.assertEqual(code, 1)

    def test_empty_refresh_of_a_large_list_fails(self):
        self.assertEqual(self.run_guard([entry(i) for i in range(991)], [])[0], 1)

    def test_invalid_inputs_are_rejected(self):
        for bad in ({"entries": []}, [{"sector": "education", "key": "x"}], [entry(1), entry(1)]):
            with self.subTest(bad=bad), self.assertRaises(SystemExit):
                self.run_guard([entry(1)], bad)
        with self.assertRaises(SystemExit):
            self.run_guard([entry(1)], [entry(1)], "--max-fraction", "1.5")

    def test_committed_list_passes_against_itself(self):
        path = Path(__file__).resolve().parents[1] / "internal/dashboard/enrolled.json"
        committed = json.loads(path.read_bytes())
        code, text = self.run_guard(committed, committed)
        self.assertEqual(code, 0)
        self.assertIn("0 added, 0 removed, 0 with a new website", text)


if __name__ == "__main__":
    unittest.main()
