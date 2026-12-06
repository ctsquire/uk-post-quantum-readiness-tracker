"""Render the dashboard's explanatory page from saved estimator results."""
import html
import json
from pathlib import Path

HERE = Path(__file__).resolve().parent


def render():
    groups = {}
    for row in json.loads((HERE / "ecc-estimates.json").read_text(encoding="utf-8")):
        groups.setdefault("ECDSA " + row["curve"], []).append(row)
    for bits in (2048, 3072, 4096):
        data = json.loads((HERE / f"rsa-{bits}.json").read_text(encoding="utf-8"))
        groups[f"RSA-{bits}"] = data["estimates"]
    rows = []
    for name, values in groups.items():
        qubits = [x["physical_qubits"] / 1e6 for x in values]
        hours = [x["runtime_ns"] / 3.6e12 for x in values]
        rows.append(f"<tr><th scope=\"row\">{html.escape(name)}</th><td>{min(qubits):.2f}–{max(qubits):.2f} million</td><td>{min(hours):.1f}–{max(hours):.1f} hours</td></tr>")
    table = "\n".join(rows)
    return f'''<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Quantum resources and TLS certificate keys</title>
<meta name="description" content="Compare estimates of the quantum computing resources needed to break TLS certificate keys observed by the UK Post-Quantum Readiness Tracker.">
<link rel="canonical" href="https://ctsquire.github.io/uk-post-quantum-readiness-tracker/quantum.html">
<style>body{{font:1rem/1.6 system-ui,sans-serif;max-width:66rem;margin:auto;padding:1.5rem;color:#1b2430;background:#fff}}table{{border-collapse:collapse;width:100%}}th,td{{border:1px solid #aaa;padding:.55rem;text-align:left}}@media(prefers-color-scheme:dark){{body{{color:#eef;background:#151b25}}a{{color:#9bd0ff}}}}</style></head>
<body><main><p><a href="./">All organisations</a></p><h1>What would it take to threaten these certificate keys?</h1>
<p>Large, fault-tolerant quantum computers could weaken RSA and elliptic-curve certificate keys. The table estimates the resources needed for one quantum algorithm under four imagined hardware settings. A machine able to run these algorithms at this scale has not been demonstrated. These numbers do not predict when one will exist, nor do they measure an organisation's overall security.</p>
<table><thead><tr><th scope="col">Observed key type</th><th scope="col">Physical qubits</th><th scope="col">Quantum run time</th></tr></thead><tbody>
{table}
</tbody></table><p>The smallest qubit count and shortest run time may come from different hardware profiles. Each range covers the four settings, not every possible machine or algorithm. The estimate is for one attempt; repeated attempts and classical post-processing can add time. A physical qubit is a hardware component; many are needed to make an error-corrected logical qubit.</p>
<h2>Where the numbers come from</h2><p>The key types were observed in the 5 December 2026 scan. Certificate observations may repeat across hosts and chains; a sample was independently checked, not every observation. Seven of 386 scan records had no certificates recorded. The full results and assumptions are in the repository's <a href="https://github.com/ctsquire/uk-post-quantum-readiness-tracker/tree/main/research">research folder</a>.</p>
<p>For elliptic curves we use published minimum-width circuit counts for an algorithm solving the elliptic-curve discrete logarithm. For RSA we use Microsoft's Ekerå–Håstad resource-estimation sample and synthetic test moduli, never the keys observed in the scan. The Q# resource estimator translates each model into physical requirements using assumed error correction. This is a model, not a key recovery experiment.</p>
<p>The four profiles use gate-based or hypothetical Majorana hardware and their built-in error-correction models, with specified gate and measurement speeds and error rates. Each allows an estimated error probability of up to 0.333 in one run. Estimates depend on these assumptions and on the selected circuit and layout; better algorithms, different error rates, omitted overheads or different hardware can change the answer substantially. See <a href="https://quantum.microsoft.com/en-us/insights/blogs/calculating-resource-estimates-for-cryptanalysis">Microsoft's explanation of the models</a>.</p>
<p>Certificate signatures and connection encryption have different roles. These figures do not say that today's connections are decrypted by a quantum computer. Planning for post-quantum migration matters separately, including for data that must remain secret for a long time.</p></main></body></html>
'''


if __name__ == "__main__":
    print(render(), end="")
