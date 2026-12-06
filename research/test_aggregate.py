import json
import unittest

from aggregate import aggregate


class AggregateTest(unittest.TestCase):
    def test_repeated_and_missing_certificates(self):
        cert = {"position": 0, "key_algorithm": "RSA", "key_bits": 2048}
        chain = {"position": 1, "key_algorithm": "RSA", "key_bits": 2048}
        records = [{"run_id": "run", "certs": [cert, chain, chain]},
                   {"run_id": "run", "certs": [cert]}, {"run_id": "run"}]
        result = aggregate(json.dumps(record) for record in records)
        self.assertEqual(result["records_without_certificates"], 1)
        self.assertEqual({row["position"]: row["count"] for row in result["counts"]}, {"leaf": 2, "chain": 2})

    def test_rejects_mixed_runs(self):
        with self.assertRaises(ValueError):
            aggregate([json.dumps({"run_id": "one"}), json.dumps({"run_id": "two"})])


if __name__ == "__main__":
    unittest.main()
