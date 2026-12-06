import json
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase

from scripts.prepare_scan_inventory import prepare


class ScanInventoryTest(TestCase):
    def test_fsa_ratings_api_is_listed_but_excluded_from_collection(self):
        source = Path(__file__).resolve().parents[1] / "data" / "organisations"
        sector = "central-government.json"
        published = json.loads((source / sector).read_text(encoding="utf-8"))
        fsa = next(org for org in published["organisations"] if org["id"] == "food-standards-agency")
        ratings = [ep for ep in fsa["endpoints"] if ep["host"] == "api.ratings.food.gov.uk"]
        self.assertEqual([ep["role"] for ep in ratings], ["api"])
        expected = dict(fsa, endpoints=[ep for ep in fsa["endpoints"] if ep not in ratings])

        with TemporaryDirectory() as directory:
            destination = Path(directory) / "collector"
            prepare(source, destination)
            collected = json.loads((destination / sector).read_text(encoding="utf-8"))
            collected_fsa = next(org for org in collected["organisations"] if org["id"] == fsa["id"])
            self.assertEqual(collected_fsa, expected)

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
