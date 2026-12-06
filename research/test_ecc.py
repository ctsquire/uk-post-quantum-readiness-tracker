import json
from pathlib import Path
import subprocess
import sys
import unittest


class ECCEstimateTest(unittest.TestCase):
    def test_reproduces_saved_estimates(self):
        root = Path(__file__).resolve().parent
        output = subprocess.check_output([sys.executable, str(root / "ecc_estimate.py")], text=True)
        actual = json.loads(output)
        expected = json.loads((root / "ecc-estimates.json").read_text(encoding="utf-8"))
        self.assertEqual(actual, expected)
        self.assertEqual(len(actual), 8)
        p256 = actual[0]
        # Microsoft's public example rounds this profile to 5.87M qubits
        # and 21 hours; allow for rounding at the displayed precision.
        self.assertAlmostEqual(p256["physical_qubits"] / 1e6, 5.87, delta=0.01)
        self.assertAlmostEqual(p256["runtime_ns"] / 3.6e12, 21, delta=0.5)

    def test_dashboard_page_matches_saved_results(self):
        from render_page import render
        page = Path(__file__).resolve().parent.parent / "internal" / "dashboard" / "quantum.html"
        self.assertEqual(page.read_text(encoding="utf-8"), render())


if __name__ == "__main__":
    unittest.main()
