import json
from pathlib import Path
from tempfile import TemporaryDirectory
from unittest import TestCase

from scripts.prepare_scan_inventory import prepare


class ScanInventoryTest(TestCase):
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
