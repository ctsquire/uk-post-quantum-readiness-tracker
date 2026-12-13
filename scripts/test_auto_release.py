import io
from pathlib import Path
import unittest

from scripts import auto_release as ar

ROOT = Path(__file__).resolve().parents[1]


class ScopeTest(unittest.TestCase):
    def run_scope(self, text):
        return ar.main(["scope"], io.StringIO(text))

    def test_enrolment_and_register_data_qualify(self):
        paths = ["internal/dashboard/enrolled.json", "data/enrolment/summary.json",
                 "data/enrolment/opt-out.txt", "data/organisations/nhs/rx1.json",
                 "data/daily/insurers.json", "docs/website-enrolment.md", "research/note.md", "README.md"]
        self.assertEqual(ar.outside_scope(paths), [])
        self.assertEqual(self.run_scope("\n".join(paths) + "\n"), 0)

    def test_code_workflows_and_embedded_data_need_a_maintainer_release(self):
        paths = ["internal/dashboard/directory.json", "internal/dashboard/directory.go",
                 "cmd/pqtracker/main.go", "scripts/enrol_websites.py", ".github/workflows/scan.yml",
                 "data/coverage/councils.json", "data/coverage/embed.go", "go.mod", "Makefile"]
        self.assertEqual(ar.outside_scope(paths), sorted(paths))
        self.assertEqual(self.run_scope("\n".join(paths)), 1)

    def test_one_disallowed_path_blocks_the_release(self):
        self.assertEqual(self.run_scope("internal/dashboard/enrolled.json\ninternal/assess/rules.go\n"), 1)

    def test_go_files_and_traversal_in_allowed_folders_are_refused(self):
        self.assertEqual(ar.outside_scope(["data/daily/embed.go", "docs/../cmd/x.go", "data/daily//x.json"]),
                         ["data/daily//x.json", "data/daily/embed.go", "docs/../cmd/x.go"])

    def test_no_change_is_not_released(self):
        self.assertEqual(self.run_scope(""), 1)
        self.assertEqual(self.run_scope("\n\n"), 1)

    def test_no_embedded_package_hides_in_an_allowed_folder(self):
        for folder in ar.ALLOWED_FOLDERS:
            with self.subTest(folder=folder):
                self.assertEqual(list((ROOT / folder).rglob("*.go")), [])


class NextVersionTest(unittest.TestCase):
    def test_bumps_the_highest_stable_patch(self):
        self.assertEqual(ar.next_version(["v1.2.0", "v1.3.0", "v1.10.2", "v1.9.9"]), "v1.10.3")

    def test_ignores_prereleases_and_other_tags(self):
        self.assertEqual(ar.next_version(["v1.3.0", "v1.4.0-rc1", "rehearsal-112-version", "v2", " v1.3.1 "]),
                         "v1.3.2")

    def test_requires_a_stable_release(self):
        with self.assertRaises(SystemExit):
            ar.next_version(["v1.0.0-beta", "latest"])

    def test_command_line(self):
        out = io.StringIO()
        import contextlib
        with contextlib.redirect_stdout(out):
            self.assertEqual(ar.main(["next"], io.StringIO("v1.2.0\nv1.3.0\n")), 0)
        self.assertEqual(out.getvalue().strip(), "v1.3.1")


if __name__ == "__main__":
    unittest.main()
