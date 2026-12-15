#!/usr/bin/env python3
"""Extracts the printable layout of ENG FORM 6116-8 from the official workbook.

Writes public/data/form_layout.json, which the Go PDF writer (internal/export)
draws: column edges, row edges, merged cells, borders, fills and label text of each
sheet's print area, in points on a US Letter page (origin top left).

Usage: scripts/.venv/bin/python scripts/extract_form_layout.py [workbook] [--out FILE]
"""
import argparse
import json
import re
import sys
from pathlib import Path

from openpyxl import load_workbook
from openpyxl.cell.rich_text import CellRichText, TextBlock
from openpyxl.styles import Border
from openpyxl.utils import get_column_letter, range_boundaries

ROOT = Path(__file__).resolve().parent.parent

PAGES = [  # key, sheet, print area
    ("hydrology", "Page 1 (Hydrology)", "A1:AS53"),
    ("vegetation", "Page 2 (Vegetation)", "A1:BM50"),
    ("soil", "Page 3 (Soil)", "A1:BN54"),
    ("vegetation2", "Vegetation Continued", "A1:BM50"),
    ("privacy", "Privacy Act Information", "A1:J4"),
]

# How Excel prints this workbook on Letter paper at 100%, measured on a PDF that
# Excel made from it. Excel rounds each column to whole printer pixels, so widths
# are a table (workbook width -> points) and not one ratio.
ROW_SCALE = 0.9667
COL_POINTS = {
    0.5546875: 3.14, 0.6640625: 3.59, 1.109375: 6.42, 1.33203125: 7.1,
    1.44140625: 7.92, 1.5546875: 8.7, 1.6640625: 9.2, 1.88671875: 10.2,
    2.6640625: 14.94, 3.44140625: 18.88, 4.0: 22.15,
}
COL_RATIO = 5.57  # points per width unit for any other width
MARGIN_LEFT, MARGIN_TOP = 0.47 * 72 + 0.6, 0.45 * 72 + 0.5

THICKNESS = {"hair": 0.3, "thin": 1.0, "medium": 1.5, "thick": 2.0, "double": 1.5}


def font_of(f, base=None):
    """(size, bold, italic, underline, script) of a cell font or an inline run font."""
    size = getattr(f, "sz", None) or (base[0] if base else 10)
    return (
        float(size),
        bool(getattr(f, "b", False)),
        bool(getattr(f, "i", False)),
        bool(getattr(f, "u", None)),
        {"superscript": 1, "subscript": -1}.get(getattr(f, "vertAlign", None), 0),
    )


def runs_of(cell):
    base = font_of(cell.font)
    value = cell.value
    if isinstance(value, CellRichText):
        parts = [
            (p.text, font_of(p.font, base)) if isinstance(p, TextBlock) else (str(p), base)
            for p in value
        ]
    else:
        parts = [(str(value), base)]
    out = []
    for text, (size, b, i, u, script) in parts:
        run = {"t": text.replace("\r", ""), "s": size}
        for key, on in (("b", b), ("i", i), ("u", u)):
            if on:
                run[key] = 1
        if script:
            run["v"] = script
        out.append(run)
    return out


def extract(ws, area):
    c1, r1, c2, r2 = range_boundaries(area)
    widths = {}
    for dim in ws.column_dimensions.values():
        for i in range(dim.min, min(dim.max, c2) + 1):
            widths[i] = 0 if dim.hidden else dim.width
    xs = [MARGIN_LEFT]
    for i in range(c1, c2 + 1):
        w = widths.get(i, 9.109375)
        xs.append(xs[-1] + (COL_POINTS.get(w) or w * COL_RATIO))
    ys = [MARGIN_TOP]
    default = ws.sheet_format.defaultRowHeight
    for r in range(r1, r2 + 1):
        dim = ws.row_dimensions[r]
        h = 0 if dim.hidden else (dim.height or default)
        ys.append(ys[-1] + h * ROW_SCALE)

    owner, merges = {}, {}
    for m in ws.merged_cells.ranges:
        if m.min_col > c2 or m.min_row > r2:
            continue
        merges[(m.min_row, m.min_col)] = (min(m.max_row, r2), min(m.max_col, c2))
        for r in range(m.min_row, min(m.max_row, r2) + 1):
            for c in range(m.min_col, min(m.max_col, c2) + 1):
                owner[(r, c)] = (m.min_row, m.min_col)

    horizontal, vertical, cells = {}, {}, {}
    for r in range(r1, r2 + 1):
        for c in range(c1, c2 + 1):
            cell = ws.cell(r, c)
            b = cell.border
            if ws.title.startswith("Privacy") and r in (1, 3):
                b = Border()  # headings; Excel prints no side borders here
            for side, store, key in (
                (b.top, horizontal, (r - 1, c)), (b.bottom, horizontal, (r, c)),
                (b.left, vertical, (c - 1, r)), (b.right, vertical, (c, r)),
            ):
                # A merged box has no inner edges; openpyxl reports its outer
                # borders on the first cell as well.
                line, pos = key
                inner = (pos, line) if store is vertical else (line, pos)
                after = (pos, line + 1) if store is vertical else (line + 1, pos)
                if inner in owner and owner[inner] == owner.get(after):
                    continue
                if side is not None and side.style:
                    w = THICKNESS.get(side.style, 1.0)
                    store[key] = max(store.get(key, 0), w)
            if owner.get((r, c), (r, c)) != (r, c):
                continue
            r_end, c_end = merges.get((r, c), (r, c))
            a = cell.alignment
            size, bold, italic, under, _ = font_of(cell.font)
            info = {"to": [r_end, c_end], "s": size}
            for key, on in (("b", bold), ("i", italic), ("u", under), ("w", a.wrap_text)):
                if on:
                    info[key] = 1
            if a.horizontal and a.horizontal != "general":
                info["h"] = a.horizontal
            if a.vertical and a.vertical != "bottom":
                info["va"] = a.vertical
            if a.indent:
                info["in"] = int(a.indent)
            if cell.number_format not in ("General", "@"):
                info["nf"] = cell.number_format
            static = cell.value not in (None, "") and cell.data_type != "f"
            if static:
                info["runs"] = runs_of(cell)
            # Blank, unlocked or formula cells are where the form's values go.
            if static or cell.data_type == "f" or not cell.protection.locked:
                cells[f"{get_column_letter(c)}{r}"] = {"at": [r, c], **info}

    def lines(store):
        """Joins neighbouring segments of equal weight: [line, from, to, weight]."""
        out = []
        for (line, pos), w in sorted(store.items()):
            if out and out[-1][0] == line and out[-1][2] == pos - 1 and out[-1][3] == w:
                out[-1][2] = pos
            else:
                out.append([line, pos - 1, pos, w])
                out[-1][1] = pos
        return [[ln, a - 1, b, w] for ln, a, b, w in out]

    footer = ws.oddFooter
    clean = lambda s: re.sub(r'&"[^"]*"|&\d+|&[BIU]', "", s or "").strip()
    return {
        "x": [round(v, 2) for v in xs],
        "y": [round(v, 2) for v in ys],
        "hlines": lines(horizontal),
        "vlines": lines(vertical),
        "cells": cells,
        "footer": [clean(footer.left.text), clean(footer.right.text)],
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("workbook", nargs="?", default=str(ROOT / "reference/3031.xlsm"))
    ap.add_argument("--out", default=str(ROOT / "public/data/form_layout.json"))
    args = ap.parse_args()
    wb = load_workbook(args.workbook, rich_text=True)
    pages = {}
    for key, sheet, area in PAGES:
        pages[key] = extract(wb[sheet], area)
        p = pages[key]
        if p["x"][-1] > 612 or p["y"][-1] > 792:
            sys.exit(f"{sheet}: print area {p['x'][-1]} x {p['y'][-1]} pt does not fit a Letter page")
    # Cells the writers rely on must exist on the form.
    for key, refs in {"hydrology": "G2 Q12 B26 AO40 B46", "vegetation": "N3 D4 D10 AT23 BC41 B45", "soil": "B6 B20 BE37 B40"}.items():
        for ref in refs.split():
            if ref not in pages[key]["cells"]:
                sys.exit(f"{key}: expected form cell {ref} not found")
    Path(args.out).write_text(json.dumps({"pages": pages}, ensure_ascii=False, separators=(",", ":")))
    print(f"wrote {args.out} ({Path(args.out).stat().st_size // 1024} KiB)")


if __name__ == "__main__":
    main()
