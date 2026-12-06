"""Estimate synthetic RSA circuit resources. No key recovery is performed."""
import json
from pathlib import Path
import sys

from qdk import qsharp
from qdk.estimator import LogicalCounts

from ecc_estimate import PROFILES

HERE = Path(__file__).resolve().parent


def main(bits):
    inputs = json.loads((HERE / "synthetic-rsa.json").read_text(encoding="utf-8"))
    modulus = inputs[str(bits)]
    # Compile the resource-only model against a synthetic modulus. The
    # operation is estimated, never simulated or run on a quantum computer.
    qsharp.eval((HERE / "rsa.qs").read_text(encoding="utf-8"))
    initial = qsharp.estimate(f"EkeraHastad({bits}, {modulus}L, 7L)",
                              {"errorBudget": 0.333})
    if initial["status"] != "success":
        raise RuntimeError(str(initial))
    logical = initial["logicalCounts"]
    rows = []
    for name, profile in PROFILES.items():
        result = LogicalCounts(logical).estimate({**profile, "errorBudget": 0.333})
        if result["status"] != "success":
            raise RuntimeError(str(result))
        physical = result["physicalCounts"]
        rows.append({"bits": bits, "profile": name,
                     "physical_qubits": physical["physicalQubits"],
                     "runtime_ns": physical["runtime"],
                     "algorithmic_logical_qubits": physical["breakdown"]["algorithmicLogicalQubits"]})
    return {"bits": bits, "logical_counts": logical, "estimates": rows}


if __name__ == "__main__":
    print(json.dumps(main(int(sys.argv[1])), indent=2))
