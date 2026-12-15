#!/usr/bin/env python3
"""Make a pycel-ready copy of the ADS workbook.

1. Re-save with openpyxl, which drops Excel's cached values (pycel would
   otherwise reuse stale cached results for some cells).
2. Rewrite INDIRECT(ADDRESS(MATCH(...)+k, col)) as INDEX over the profile rows
   (pycel returns a reference instead of a value for INDIRECT).

Optional patches correct documented workbook quirks, to isolate the remaining
differences from the engine:
  --fix-faint         redox contrast "Faint" test checks the matrix chroma (BT)
                      instead of the redox chroma (BX) a second time (column CA)
  --fix-continuation  interruption sums count a layer's thickness on its first
                      row only, not on every redox continuation row
"""
import argparse, re
import openpyxl
from openpyxl.utils import get_column_letter

ap = argparse.ArgumentParser()
ap.add_argument('src'); ap.add_argument('dst')
ap.add_argument('--fix-faint', action='store_true')
ap.add_argument('--fix-continuation', action='store_true')
a = ap.parse_args()

wb = openpyxl.load_workbook(a.src, keep_vba=True)
ws = wb['Page 3 (Soil)']
rx = re.compile(r'INDIRECT\(ADDRESS\((MATCH\(TRUE,\$DC\d+:\$DC\$\d+,0\))\+(\d+),(\d+)\)\)')
n_ind = 0
for sheet in wb:
    for row in sheet.iter_rows():
        for c in row:
            if isinstance(c.value, str) and 'INDIRECT' in c.value:
                new = rx.sub(lambda m: (lambda col: f'INDEX(${col}$6:${col}$17,{m.group(1)}+{int(m.group(2)) - 5})')(
                    get_column_letter(int(m.group(3)))), c.value)
                if 'INDIRECT' in new:
                    raise SystemExit(f'unsupported INDIRECT in {sheet.title}!{c.coordinate}: {c.value[:120]}')
                c.value = new; n_ind += 1
n_faint = n_cont = 0
for r in range(6, 18):
    if a.fix_faint:
        f = ws[f'CA{r}'].value
        old = f'$BS{r}<=3,OR($BX{r}=2,$BX{r}=1,$BX{r}=""))'
        if old not in f:
            raise SystemExit(f'CA{r}: Faint test not found; has the workbook changed?')
        ws[f'CA{r}'].value = f.replace(old, f'$BS{r}<=3,OR($BT{r}=2,$BT{r}=1,$BT{r}=""))'); n_faint += 1
    if a.fix_continuation:
        for c in ws[r]:
            v = c.value
            if isinstance(v, str) and v.startswith('=') and f'$BP{r}-$BO{r}' in v and f'$BT{r}>2' in v and 'SUM(' in v:
                c.value = v.replace(f'$BT{r}>2,', f'$B{r}<>"",$BT{r}>2,'); n_cont += 1
wb.save(a.dst)
print(f'{a.dst}: {n_ind} INDIRECT rewritten, {n_faint} Faint fixes, {n_cont} continuation fixes')
