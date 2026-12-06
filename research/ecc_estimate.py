"""Run the published ECC logical model through QDK's legacy estimator."""
import json
from pathlib import Path

from qdk import qsharp

PROFILES = {
    "gate_ns_e3": {"qubitParams": {"name": "qubit_gate_ns_e3"}},
    "gate_ns_e4": {"qubitParams": {"name": "qubit_gate_ns_e4"}},
    "majorana_ns_e4": {"qubitParams": {"name": "qubit_maj_ns_e4"}, "qecScheme": {"name": "floquet_code"}},
    "majorana_ns_e6": {"qubitParams": {"name": "qubit_maj_ns_e6"}, "qecScheme": {"name": "floquet_code"}},
}


def main():
    qsharp.eval(Path(__file__).with_name("ecc.qs").read_text(encoding="utf-8"))
    rows = []
    for bits in (256, 384):
        for name, profile in PROFILES.items():
            result = qsharp.estimate(f"ECCEstimate({bits})", {**profile, "errorBudget": 0.333})
            if result["status"] != "success":
                raise RuntimeError(f"{bits} {name}: {result}")
            physical = result["physicalCounts"]
            rows.append({"curve": f"P-{bits}", "profile": name,
                         "physical_qubits": physical["physicalQubits"],
                         "runtime_ns": physical["runtime"],
                         "algorithmic_logical_qubits": physical["breakdown"]["algorithmicLogicalQubits"]})
    print(json.dumps(rows, indent=2))


if __name__ == "__main__":
    main()
