"""Recompute every saved resource estimate and fail on differences."""
import json
from pathlib import Path
import subprocess
import sys

HERE = Path(__file__).resolve().parent


def run(script, *args):
    return json.loads(subprocess.check_output([sys.executable, str(HERE / script), *args], text=True))


def main():
    ecc = run("ecc_estimate.py")
    expected_ecc = json.loads((HERE / "ecc-estimates.json").read_text(encoding="utf-8"))
    if ecc != expected_ecc:
        raise ValueError("ECC differs from the saved estimates")
    count = len(ecc)
    for bits in (2048, 3072, 4096):
        result = run("rsa_estimate.py", str(bits))
        expected = json.loads((HERE / f"rsa-{bits}.json").read_text(encoding="utf-8"))
        if result != expected:
            raise ValueError(f"RSA-{bits} differs from the saved estimate")
        count += len(result["estimates"])
        print(f"RSA-{bits}: {len(result['estimates'])} profiles passed", flush=True)
    print(f"estimator cases passed: {count}, failed: 0")


if __name__ == "__main__":
    main()
