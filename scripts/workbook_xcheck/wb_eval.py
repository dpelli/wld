"""Evaluate the ADS workbook's soil indicator blocks (Page 3 row 18) with pycel.

Usage: python wb_eval.py prepared.xlsm cases.json out.json
"""
import json, os, sys, time
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import xlplugins  # noqa: F401  (patches pycel before loading)
from pycel import ExcelCompiler
CELLS = 'CK18 CQ18 CU18 DB18 DJ18 DO18 DW18 EE18 EH18 ES18 EU18 EZ18 FF18 FJ18 FK18 FO18 FQ18 FR18 FX18 GF18 GJ18 GM18 GN18 GR18 GV18 GW18 HC18 HD18 HH18 HI18 HT18 HW18 HY18 IG18 IN18 IU18 JA18'.split()
P3, P1 = "'Page 3 (Soil)'!", "'Page 1 (Hydrology)'!"
COLS = ['B', 'H', 'R', 'V', 'AE', 'AI', 'AM', 'AQ']
inputs = [P3 + f'{c}{r}' for r in range(6, 18) for c in COLS] + [P3 + 'G36', P3 + 'K37', P1 + 'L6', P1 + 'P28', P1 + 'P29']

def num(s):
    try: f = float(s); return int(f) if f.is_integer() else f
    except (TypeError, ValueError): return s

def rows_for(case):
    rows = []
    for l in case['layers']:
        rfs = l['redoxFeatures'] or [None]
        for k, rf in enumerate(rfs):
            r = {}
            if k == 0:
                r.update(B=f"{l['depthStart']}-{l['depthEnd']}", H=l['matrixColor'], R=num(l['matrixPct']), AQ=l['texture'])
            if rf:
                r.update(V=rf['color'], AE=num(rf['pct']), AI=rf['type'], AM=rf['location'])
            rows.append(r)
    return rows[:12]


def compiler(path):
    xl = ExcelCompiler(filename=path, plugins=['xlplugins'])
    for a in inputs: xl.evaluate(a)
    for c in CELLS: xl.evaluate(P3 + c)
    return xl

def load_case(xl, case):
    vals = {a: None for a in inputs}
    rows = rows_for(case)
    for i, r in enumerate(rows):
        for c, v in r.items(): vals[P3 + f'{c}{6 + i}'] = v
    vals[P3 + 'G36'] = case['restrictiveType'] or None
    vals[P3 + 'K37'] = num(case['restrictiveDepth']) if case['restrictiveDepth'] else None
    vals[P1 + 'L6'] = case['subregion']
    vals[P1 + 'P28'] = 'X' if case['marl'] else ''
    vals[P1 + 'P29'] = 'X' if case['c1'] else ''
    for a, v in vals.items(): xl.set_value(a, v)
    # pycel only resets dependents it has already discovered (IF branches are lazy),
    # so clear every formula cell to force a full recalculation for this case.
    from pycel.excelcompiler import _CellRange
    for cell in xl.cell_map.values():
        if isinstance(cell, _CellRange) or getattr(cell, 'formula', None):
            cell.value = None
    return rows


if __name__ == '__main__':
    wb_path, cases_path, out_path = sys.argv[1:4]
    xl = compiler(wb_path)
    cases = json.load(open(cases_path))
    out, t0 = {}, time.time()
    for n, case in enumerate(cases):
        load_case(xl, case)
        out[case['id']] = {c: ('' if (v := xl.evaluate(P3 + c)) in (None, False) else str(v)) for c in CELLS}
        if n % 250 == 0:
            print(f'  workbook: {n}/{len(cases)} ({time.time() - t0:.0f} s)', file=sys.stderr)
    json.dump(out, open(out_path, 'w'), indent=1)
