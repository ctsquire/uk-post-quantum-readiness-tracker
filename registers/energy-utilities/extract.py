"""Extract selected administrative fields from saved regulator downloads."""
import re
from html import unescape


def plain(value):
    return " ".join(unescape(re.sub("<[^>]+>", " ", value)).split())


def between(text, start, end):
    _, first, rest = text.partition(start)
    section, last, _ = rest.partition(end)
    if not first or not last:
        raise ValueError(f"missing section between {start} and {end}")
    return section


def links(section):
    return [plain(x) for x in re.findall(r"<a\s[^>]*>(.*?)</a>", section, re.S) if plain(x)]


# Some Ofgem labels and names wrap above the line with the number.
ROLES = {
    "ELECTRICITY DISTRIBUTION": "distribution",
    "(INDEPENDENT)": "independent-distribution",
    "ELECTRICITY TRANSMISSION": "transmission",
    "ELECTRICITY SYSTEM OPERATOR": "system",
    "ELECTRICITY INTERCONNECTOR": "interconnector",
    "DOM)": "dual",
    "ELECTRICITY SUPPLY (NON-DOMESTIC)": "business",
    "GAS SUPPLIER (DOMESTIC & NON-DOM)": "dual",
    "GAS SUPPLIER (NON-DOMESTIC)": "business",
    "NETWORK)": "private",
    "GAS TRANSPORTER": "transport",
    "GAS TRANSPORTER (IGTS)": "independent-transport",
    "GAS TRANSPORTER (NTS)": "transmission",
    "GAS INTERCONNECTOR": "interconnector",
}


def ofgem(text):
    previous = ""
    for line in text.splitlines():
        if not line.strip():
            continue
        label, *fields = re.split(r"  +", line.strip())
        if label in ROLES:
            if not fields and label == "ELECTRICITY DISTRIBUTION":
                previous = label
                continue
            if not fields and label == "ELECTRICITY SUPPLY (NON-DOMESTIC)":
                yield "business", "", ""
            else:
                if len(fields) < 2:
                    raise ValueError("incomplete row " + line)
                name = " ".join(fields[:-1])
                if name in ("PLC", "LTD."):
                    name = previous + " " + name
                yield ROLES[label], name, fields[-1]
        previous = line.strip()


def extract(folder):
    from pypdf import PdfReader

    for key in ("gbe", "gbg"):
        for page in PdfReader(folder / key).pages:
            for row in ofgem(page.extract_text(extraction_mode="layout")):
                yield key, *row

    def read(key):
        return (folder / key).read_text(encoding="utf8")

    ni = read("nie")
    for name in links(between(ni, "Supply Licences", "Generation Licences")):
        yield "nie", "supply", name, ""
    for name in links(between(ni, "Other types of licence", "Access to statutory register")):
        if name == "Generic electricity distribution licence" or "SEM operator" in name:
            continue
        if "system operator" in name:
            role = "system"
        elif "distribution" in name:
            role = "distribution"
        else:
            role = "transmission"
        yield "nie", role, name, ""

    gas = between(read("nig"), "Current gas licence holders", "Storage licence")
    for name in links(between(gas, "Conveyance licences", "Supply licences")):
        role = "distribution" if "Distribution" in name or "Evolve" in name else "transmission"
        yield "nig", role, name, ""
    for name in links(gas.split("Supply licences", 1)[1]):
        yield "nig", "supply", name, ""
    if "NIW Licence" in read("niw"):
        yield "niw", "water-sewerage", "NI Water", ""
    if "Scottish Water, as the wholesaler" in plain(read("scw")):
        yield "scw", "water-wholesale", "Scottish Water", ""
    found = 0
    for key in ("sc", "sc2"):
        html = read(key)
        for name in re.findall(r'<div class="listing-header"><h5>(.*?)</h5>', html, re.S):
            found += 1
            yield key, "water-retail", plain(name), ""
    if not re.search(rf"\b{found} retailers found\b", plain(read("sc"))):
        raise ValueError("check WICS pagination")

    names = {}
    for country in ("wales", "england"):
        for item in re.findall(r"<li>(.*?)</li>", read(country), re.S):
            parts = plain(item).split(" | ")
            if len(parts) == 2 and re.fullmatch("[A-Z]{3}", parts[0]):
                names[parts[0]] = parts[1]
    for key in ("englanda", "walesa"):
        for row in re.findall(r"<tr[^>]*>(.*?)</tr>", read(key), re.S):
            code = plain(row).split()[0]
            if code not in ("Company", "Total"):
                yield key, "drinking-water", names[code], code
