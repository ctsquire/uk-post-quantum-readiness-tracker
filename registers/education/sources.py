"""Read only administrative fields from the public education lists."""

from datetime import date, timedelta
import html
import re
from xml.etree import ElementTree as ET
from zipfile import ZipFile


def clean(value):
    return " ".join(value.split())


def require(condition, reason):
    if not condition:
        raise ValueError(reason)


def sheets(path, wanted=None, columns=None):
    """Read selected cached XLSX values. Stream the large UKPRN index."""
    with ZipFile(path) as book:
        def xml(member):
            return ET.fromstring(book.read("xl/" + member + ".xml"))

        def strings(node):
            return "".join(t.text or "" for t in node.findall(".//{*}t"))

        shared = []
        if "xl/sharedStrings.xml" in book.namelist():
            shared = [strings(s) for s in xml("sharedStrings")]
        files = {}
        for rel in ET.fromstring(book.read("xl/_rels/workbook.xml.rels")):
            files[rel.get("Id")] = rel.get("Target")
        for sheet in xml("workbook").findall(".//{*}sheet"):
            name = sheet.attrib["name"]
            if wanted and name not in wanted:
                continue
            key = next(v for k, v in sheet.items() if k.endswith("}id"))
            target = files[key]
            member = target[1:] if target.startswith("/") else "xl/" + target
            data = []
            with book.open(member) as stream:
                for _, row in ET.iterparse(stream):
                    if row.tag.rsplit("}", 1)[-1] != "row":
                        continue
                    cells = {}
                    for cell in row.findall("{*}c"):
                        col = cell.attrib["r"].rstrip("0123456789")
                        if columns and col not in columns:
                            continue
                        value = cell.findtext("{*}v") or strings(cell)
                        if cell.get("t") == "s":
                            value = shared[int(value)]
                        if value.strip():
                            cells[col] = value.strip()
                    if cells:
                        data.append(cells)
                    row.clear()
            yield name, data


def provider_index(path):
    rows = dict(sheets(path, {"All_subjects"}, {"A", "B"}))["All_subjects"]
    require(rows[1] == {"A": "UKPRN", "B": "Provider name"}, "UKPRN index format")
    result = {}
    for row in rows[2:]:
        number = row["A"]
        if re.fullmatch("[0-9]{8}", number):
            name = clean(row["B"])
            require(result.setdefault(number, name) == name, f"Conflicting names for {number}")
    require(result, "Empty UKPRN index")
    return result


def england(path):
    tabs = {"Register": "ofs", "de-registration_under_s.22": "s22",
            "deregistration_under_S.18": "s18"}
    book = dict(sheets(path, tabs, set("ABCDGIN")))
    for sheet, role in tabs.items():
        rows = book[sheet]
        current = role == "ofs"
        number, trading = ("D", "C") if current else ("C", "B")
        header = rows[2]
        require("legal name" in header["A"] and "UKPRN" in header[number]
                and "trading" in header[trading], f"Unexpected {sheet} format")
        if current:
            require("Embedded" in header["B"] and "degree awarding" in header["N"]
                    and "Category" in header["I"], "OfS register columns")
        else:
            require("removal" in header["G"], "OfS removal columns")
        require(len(rows) > 3, f"Empty {sheet}")
        for r in rows[3:]:
            def labels(col):
                value = r.get(col, "")
                if value.lower() == "not applicable":
                    return ""
                return " | ".join(clean(s) for s in value.splitlines() if s.strip())

            yield dict(role=role, name=clean(r["A"]), number=r[number],
                       category=clean(r["I"]) if current else "",
                       trading=labels(trading), embedded=labels("B") if current else "",
                       awards=clean(r.get("N", "")) if current else "",
                       removal="" if current else (date(1899, 12, 30) + timedelta(days=int(r["G"]))).isoformat())


def wales(path):
    rows = dict(sheets(path, columns=set("ACLOPS")))["Register Export_ENG"]
    header = rows[1]
    require(header["A"] == "Provider name" and header["C"] == "Registration type"
            and "Company" in header["O"] and "Charity" in header["L"]
            and "taught" in header["P"] and "research" in header["S"], "Medr format")
    require(len(rows) > 2, "Empty Medr register")
    for r in rows[2:]:
        require(r["C"] in {"Core", "Alternative"}, "Review Medr registration type")
        yield dict(role="medr", name=clean(r["A"]), category=r["C"],
                   company=r.get("O", ""), charity=r.get("L", ""),
                   awards=f'taught={r.get("P", "")} | research={r.get("S", "")}')


def scotland(path):
    book = dict(sheets(path, columns={"A"}))
    require(book.pop("Sector Budget")[1]["A"] == "Sector" and book, "SFC total")
    for title, rows in book.items():
        require(title.endswith(" Budget") and "Funding allocations to universities" in rows[0]["A"],
                f"Unexpected SFC sheet {title}")
        yield dict(role="sfc", name=clean(rows[1]["A"]))


def links(section):
    labels = re.findall(r"<a\b[^>]*>(.*?)</a>", section, re.S)
    require(labels and len(labels) == len(re.findall(r"<a\b", section)), "Broken provider links")
    return [clean(html.unescape(re.sub("<[^>]+>", "", s))) for s in labels]


def northern_ireland(path):
    page = path.read_text(encoding="utf-8")
    start = page.index("Current Northern Ireland recognised bodies are:")
    end = page.index("<p>In addition to institutions awarding degrees", start)
    recognised = page[start:end]
    require(recognised.count("<p>") == len(links(recognised)), "Check NI recognised list")
    for name in links(recognised):
        yield dict(role="ni-recognised", name=name)
    start = page.index("current Northern Ireland listed bodies are:", end)
    section = page[start:page.index("If your provider is not listed above", start)]
    require(section.count("<li>") == len(links(section)), "Check NI listed bodies")
    for name in links(section):
        yield dict(role="ni-listed", name=name)


def welsh_awards(path):
    page = path.read_text(encoding="utf-8")
    start = page.index("<p>Recognised bodies are higher learning institutions")
    section = page[start:page.index("</div>", start)]
    require(section.count("<p>") == len(links(section)) + 1, "Check Welsh recognised list")
    for name in links(section):
        yield dict(role="wales-recognised", name=name)


def memberships(raw):
    yield from england(raw / "eng.xlsx")
    yield from wales(raw / "wal.xlsx")
    yield from scotland(raw / "sco.xlsx")
    yield from northern_ireland(raw / "ni")
    yield from welsh_awards(raw / "welsh")
