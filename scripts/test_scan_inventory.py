import json
from pathlib import Path
from shutil import copytree
import subprocess
from tempfile import TemporaryDirectory
from unittest import TestCase

from scripts.prepare_scan_inventory import prepare


class ScanInventoryTest(TestCase):
    def test_discovery_addition_preserves_every_existing_collection_choice(self):
        root = Path(__file__).resolve().parents[1]
        candidates = json.loads((root / "internal/nhsimport/testdata/discovery-new.json").read_text())
        trust = next(org for org in candidates if org["register"]["identifier"] == "ODS T01")
        with TemporaryDirectory() as directory:
            work = Path(directory)
            register = work / "data/organisations"
            copytree(root / "data/organisations", register)
            before, after = work / "before", work / "after"
            prepare(register, before)
            decisions = work / "data/nhs-discovery"
            decisions.mkdir()
            source = trust["register"]["url"]
            (decisions / "T01.json").write_text(json.dumps({
                "date": "2026-12-06", "name": trust["name"], "status": "verified",
                "finding": "The fixture register identifies this trust and website.",
                "sources": [source], "website": {"host": "valley.example.org", "source": source},
            }))
            report = work / "ods.json"
            report.write_text(json.dumps({"new": candidates}))
            command = ["node", str(root / "scripts/nhs-discovery.cjs")]
            subprocess.run([*command, "prepare", str(report), "T01"], cwd=work, check=True)
            subprocess.run([*command, "check"], cwd=work, check=True)
            prepare(register, after)
            for old in before.glob("*.json"):
                expected = json.loads(old.read_text(encoding="utf-8"))
                if old.name == "nhs-trusts.json":
                    expected["organisations"].append(trust)
                self.assertEqual(json.loads((after / old.name).read_text(encoding="utf-8")), expected)

    def test_daily_inventory_preserves_all_but_three_register_entries(self):
        def organisations(directory):
            return {org["id"]: org for path in directory.glob("*.json")
                    for org in json.loads(path.read_bytes())["organisations"]}

        source = Path(__file__).resolve().parents[1] / "data" / "organisations"
        expected = organisations(source)
        for org_id, host in [("food-standards-agency", "api.ratings.food.gov.uk"),
                             ("monzo-bank", "openbanking.monzo.com")]:
            entries = expected[org_id]["endpoints"]
            entries.remove(next(e for e in entries if (e["role"], e["host"]) == ("api", host)))
        domains = expected["monzo-bank"]["mail_domains"]
        domains.remove(next(d for d in domains if d["domain"] == "monzo.com"))

        with TemporaryDirectory() as directory:
            destination = Path(directory) / "collector"
            prepare(source, destination)
            self.assertEqual(organisations(destination), expected)

    def test_only_the_two_listed_monzo_entries_are_withheld(self):
        website = {"host": "monzo.com", "role": "website"}
        login = {"host": "web.monzo.com", "role": "login"}
        api = {"host": "openbanking.monzo.com", "role": "api"}
        other_api = {"host": "api.example.org", "role": "api"}
        mail = {"domain": "monzo.com"}
        other_mail = {"domain": "example.org"}
        monzo = {
            "id": "monzo-bank",
            "endpoints": [website, login, api, other_api],
            "mail_domains": [mail, other_mail],
        }
        other = dict(monzo, id="another-bank")
        register = {"organisations": [monzo, other]}

        with TemporaryDirectory() as directory:
            source = Path(directory)
            bank_file = source / "banks.json"
            bank_file.write_text(json.dumps(register), encoding="utf-8")
            destination = source / "collector"
            prepare(source, destination)
            collected = json.loads((destination / bank_file.name).read_text(encoding="utf-8"))
            self.assertEqual(json.loads(bank_file.read_text(encoding="utf-8")), register)
            self.assertEqual(collected["organisations"], [
                dict(monzo, endpoints=[website, login, other_api], mail_domains=[other_mail]),
                other,
            ])
