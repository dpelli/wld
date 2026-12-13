#!/usr/bin/env python3
"""Extract reference data from the USACE NCNE ADS workbook (3031.xlsm) into JSON.

Usage:
    python scripts/extract_reference_data.py [path/to/3031.xlsm] [--out public/data]

Writes:
    plants.json      Plant List (named range Plant_List, 'Plant List'!A3:C29710)
    munsell.json     Master Soil List, hue differential table, contrast table, form pick lists
    subregions.json  States, LRR/MLRA subregions, eligibility lists and per-indicator rules

Cell locations are documented in reference/3031_ADS_workbook_spec.md and in the
comments below. The script fails (non-zero exit) if any self-check does not pass.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

try:
    import openpyxl
except ImportError:  # pragma: no cover
    sys.exit("openpyxl is required: pip install -r scripts/requirements.txt")

ROOT = Path(__file__).resolve().parent.parent
DEFAULT_XLSM = ROOT / "reference" / "3031.xlsm"
DEFAULT_OUT = ROOT / "public" / "data"

PAGE1 = "Page 1 (Hydrology)"
PAGE3 = "Page 3 (Soil)"
PLANTS = "Plant List"

VALID_STATUS = {"OBL", "FACW", "FAC", "FACU", "UPL"}


def s(v) -> str:
    """Cell value as a string ('' for None)."""
    if v is None:
        return ""
    if isinstance(v, float) and v.is_integer():
        return str(int(v))
    return str(v)


def column_values(ws, col: str, first: int, last: int) -> list:
    return [ws[f"{col}{r}"].value for r in range(first, last + 1)]


def run_until_blank(ws, col: str, first: int) -> list[tuple[int, object]]:
    out, r = [], first
    while ws[f"{col}{r}"].value not in (None, ""):
        out.append((r, ws[f"{col}{r}"].value))
        r += 1
    return out


# --------------------------------------------------------------------------
# Plants
# --------------------------------------------------------------------------
def extract_plants(wb) -> list[dict]:
    ws = wb[PLANTS]
    # Plant_List = A3:C29710 ; Selectable_Plants = A3:A14529 (dropdown range)
    plant_first, plant_last = 3, 29710
    selectable_last = 14529
    for name, dest in wb.defined_names.items():
        if name == "Plant_List":
            m = re.search(r"\$A\$(\d+):\$C\$(\d+)", dest.attr_text)
            plant_first, plant_last = int(m.group(1)), int(m.group(2))
        if name == "Selectable_Plants":
            selectable_last = int(re.search(r":\$A\$(\d+)", dest.attr_text).group(1))

    records: list[dict] = []
    index: dict[str, dict] = {}
    last: dict | None = None
    for r, (name, ncne, ncgl) in enumerate(
        ws.iter_rows(min_row=plant_first, max_row=plant_last, max_col=3, values_only=True),
        start=plant_first,
    ):
        raw = s(name)
        if not raw.strip():
            continue
        if raw.startswith(" "):
            # Indented row = common name of the preceding scientific name.
            if last is not None and "common" not in last:
                last["common"] = raw.strip()
            continue
        key = raw.strip().lower()
        if key in index:  # VLOOKUP returns the first match
            last = index[key]
            continue
        rec: dict = {"name": raw.strip()}
        a, b = s(ncne).strip().upper(), s(ncgl).strip().upper()
        if a in VALID_STATUS:
            rec["ncne"] = a
        if b in VALID_STATUS:
            rec["ncgl"] = b
        if r <= selectable_last:
            rec["sel"] = 1
        records.append(rec)
        index[key] = rec
        last = rec
    return records


# --------------------------------------------------------------------------
# Munsell
# --------------------------------------------------------------------------
MUNSELL_RE = re.compile(r"^\s*([0-9.]*[A-Z]+)\s+([0-9.]+)\s*/\s*([0-9.]*)\s*$")


def parse_munsell(code: str):
    m = MUNSELL_RE.match(code)
    if not m:
        raise ValueError(f"Unparseable Munsell code: {code!r}")
    hue, value, chroma = m.group(1), float(m.group(2)), m.group(3)
    return hue, value, (float(chroma) if chroma else 0.0)


def num(x: float):
    return int(x) if float(x).is_integer() else x


def extract_munsell(ws) -> dict:
    # Master Soil List BO59:BR494 (header row 58)
    assert s(ws["BO57"].value).strip() == "Master Soil List", ws["BO57"].value
    colors = []
    r = 59
    while s(ws[f"BO{r}"].value).strip():
        code = s(ws[f"BO{r}"].value).strip()
        hue, value, chroma = parse_munsell(code)
        colors.append(
            {
                "code": code,
                "hue": hue,
                "value": num(value),
                "chroma": num(chroma),
                "depleted": bool(int(ws[f"BP{r}"].value or 0)),
                "redox": bool(int(ws[f"BQ{r}"].value or 0)),
                "gleyed": bool(int(ws[f"BR{r}"].value or 0)),
            }
        )
        r += 1

    # Hue differential table CC59:CD78 ("N" has no number: handled specially)
    hue_order = []
    for row in range(59, 79):
        hue = s(ws[f"CC{row}"].value).strip()
        if not hue:
            continue
        idx = ws[f"CD{row}"].value
        hue_order.append({"hue": hue, "index": None if idx in (None, "") else int(idx)})

    # Contrast determination table CF59:CJ442 (hue diff, value diff, chroma diff)
    # columns CF(84) CG(85) CH(86) CI(87, combo key) CJ(88)
    contrast = {}
    for row in ws.iter_rows(min_row=59, max_row=600, min_col=84, max_col=88, values_only=True):
        dh, dv, dc, _key, label = row
        if dh is None or label is None:
            continue
        key = f"{int(dh)}-{float(dv):.1f}-{int(dc)}"
        contrast[key] = s(label).split(" ")[0]

    return {
        "colors": colors,
        "hueOrder": hue_order,
        "contrast": contrast,
        "textures": [s(v) for _, v in run_until_blank(ws, "BX", 58)],
        "redoxTypes": [s(v) for _, v in run_until_blank(ws, "BT", 58)],
        "redoxLocations": [s(v) for _, v in run_until_blank(ws, "BV", 58)],
        "reducedMatrixRemark": s(ws["BQ53"].value).strip(),
    }


# --------------------------------------------------------------------------
# Subregions & indicator eligibility
# --------------------------------------------------------------------------
LIST_RE = re.compile(r"MATCH\('Page 1 \(Hydrology\)'!\$?L\$?6,\$CO\$(\d+)(?::\$CO\$(\d+))?,0\)")
SRC_RE = re.compile(r"(?:IFERROR\()?(?:IF\()?([A-Z]{1,2}\d+)(=\"X\"|=\"\?\"|<>\"\")?")
CODE_RE = re.compile(r"\(([ASF]\d+)\)")

# Form checkbox column -> helper column, and group of the indicator
GROUPS = {"B": ("BO", "standard"), "V": ("BP", "standard"), "AT": ("BQ", "problematic")}
LABEL_COLS = {"B": ("C", "D"), "V": ("W", "X"), "AT": ("AU", "AV")}


def parse_rule(formula: str) -> dict:
    """Turn one BO/BP/BQ 20-33 formula into a declarative rule."""
    f = formula.lstrip("=")
    rule: dict = {"list": None, "mode": None, "gate": None}
    m = SRC_RE.match(f)
    if not m:
        raise ValueError(f"Unrecognised indicator formula: {formula}")
    rule["source"] = m.group(1)
    cond = m.group(2)
    rule["when"] = {'="X"': "X", '="?"': "?", '<>""': "any", None: "any"}[cond]
    lm = LIST_RE.search(f)
    if lm:
        a, b = int(lm.group(1)), int(lm.group(2) or lm.group(1))
        rule["list"] = f"CO{a}:CO{b}"
        # IF(ISNA(MATCH(...)),"",<value>) -> subregion must be IN the list
        # IF(ISNA(MATCH(...)),<value>,"") -> subregion must NOT be in the list
        after = f[lm.end():]
        rule["mode"] = "in" if after.startswith('),""') else "notIn"
    if "$BS$24" in f:
        rule["gate"] = "BS24"
    # Value written when all conditions hold: the remaining "X"/"?" literal,
    # or the source cell's own value when the formula passes it through.
    body = f[m.end():] if cond else f
    literals = re.findall(r'"(X|\?)"', body)
    rule["result"] = literals[0] if literals else "source"
    return rule


def extract_subregions(wb, wb_formulas) -> dict:
    p1 = wb[PAGE1]
    p3 = wb[PAGE3]
    p3f = wb_formulas[PAGE3]
    states = [s(v) for _, v in run_until_blank(p1, "AV", 38)]
    subregions = [s(v) for _, v in run_until_blank(p1, "AV", 55)]

    # Lists referenced by indicator formulas live in CO58:CO122.
    co = {r: s(p3[f"CO{r}"].value).strip() for r in range(58, 123)}

    rules = []
    lists: dict[str, list[str]] = {}
    for form_col, (helper_col, group) in GROUPS.items():
        for r in range(20, 34):
            f = p3f[f"{helper_col}{r}"].value
            if not isinstance(f, str) or not f.startswith("="):
                continue
            label_cols = LABEL_COLS[form_col]
            label = " ".join(s(p3[f"{c}{r}"].value) for c in label_cols).strip()
            cm = CODE_RE.search(label)
            if not cm:
                raise ValueError(f"No indicator code in label at {form_col}{r}: {label!r}")
            rule = {"code": cm.group(1), "group": group, "cell": f"{form_col}{r}", **parse_rule(f)}
            rule["label"] = re.sub(r"\s+", " ", label)
            rules.append(rule)
            if rule["list"]:
                a, b = (int(x[2:]) for x in rule["list"].split(":"))
                lists[rule["list"]] = [co[i] for i in range(a, b + 1) if co[i]]

    # Combination blocks (row 53) and F1 restricted to CO58:CO80 too.
    lists.setdefault("CO58:CO80", [co[i] for i in range(58, 81) if co[i]])

    return {
        "states": states,
        "subregions": subregions,
        "regionByState": {
            "NCNE": ["CT", "MA", "ME", "NH", "NJ", "NY", "PA", "RI", "VT"],
            "NCGL": ["IL", "IN", "MI", "MN", "WI"],
        },
        "ohioRegion": {"NCNE": ["LRR R", "LRR R, MLRA 139"], "NCGL": ["LRR L", "LRR L, MLRA 99"]},
        "lists": lists,
        "indicatorEligibility": rules,
    }


# --------------------------------------------------------------------------
def write_json(path: Path, data) -> int:
    text = json.dumps(data, ensure_ascii=False, separators=(",", ":"))
    path.write_text(text, encoding="utf-8")
    json.loads(path.read_text(encoding="utf-8"))  # round-trip check
    return path.stat().st_size


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("xlsm", nargs="?", default=str(DEFAULT_XLSM))
    ap.add_argument("--out", default=str(DEFAULT_OUT))
    args = ap.parse_args(argv)

    src = Path(args.xlsm)
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    print(f"Reading {src} …")
    wb = openpyxl.load_workbook(src, data_only=True, keep_vba=False)
    wb_f = openpyxl.load_workbook(src, data_only=False, keep_vba=False)

    plants = extract_plants(wb)
    munsell = extract_munsell(wb[PAGE3])
    subregions = extract_subregions(wb, wb_f)

    errors = []
    if len(plants) < 20000:
        errors.append(f"plants: expected > 20000 records, got {len(plants)}")
    if len(munsell["colors"]) != 436:
        errors.append(f"munsell: expected 436 colors, got {len(munsell['colors'])}")
    if len(munsell["contrast"]) != 384:
        errors.append(f"munsell: expected 384 contrast rows, got {len(munsell['contrast'])}")
    if len(subregions["subregions"]) != 32:
        errors.append(f"subregions: expected 32, got {len(subregions['subregions'])}")
    if len(subregions["states"]) != 15:
        errors.append(f"states: expected 15, got {len(subregions['states'])}")
    if not munsell["reducedMatrixRemark"].startswith("The presence of a reduced matrix"):
        errors.append("munsell: reduced matrix remark not found at BQ53")
    if len(subregions["indicatorEligibility"]) < 30:
        errors.append(f"eligibility: expected >= 30 rules, got {len(subregions['indicatorEligibility'])}")

    sizes = {
        "plants.json": write_json(out / "plants.json", plants),
        "munsell.json": write_json(out / "munsell.json", munsell),
        "subregions.json": write_json(out / "subregions.json", subregions),
    }
    sel = sum(1 for p in plants if p.get("sel"))
    print(f"  plants:      {len(plants):>6} records ({sel} selectable, "
          f"{sum(1 for p in plants if 'ncne' in p)} with NCNE status)")
    print(f"  munsell:     {len(munsell['colors']):>6} colors, {len(munsell['contrast'])} contrast rows, "
          f"{len(munsell['hueOrder'])} hues")
    print(f"  subregions:  {len(subregions['subregions']):>6} subregions, "
          f"{len(subregions['indicatorEligibility'])} indicator rules, {len(subregions['lists'])} lists")
    for name, size in sizes.items():
        print(f"  {name:<16} {size / 1024:8.1f} KiB")
    if errors:
        print("\nSELF-CHECK FAILED:\n  " + "\n  ".join(errors), file=sys.stderr)
        return 1
    print("Self-checks passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
