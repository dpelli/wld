#!/usr/bin/env python3
"""Compare workbook and engine soil block results: python compare.py wb.json engine.json"""
import collections, json, sys
wb, go = json.load(open(sys.argv[1])), json.load(open(sys.argv[2]))
norm = lambda v: '?' if v == '?C' else (v or '')  # the engine reports combinations as "?C" too
diff, fired, total = collections.defaultdict(list), collections.Counter(), 0
for cid, w in wb.items():
    for cell, wv in w.items():
        total += 1
        fired[cell] += bool(wv)
        gv = go.get(cid, {}).get(cell, '')
        if norm(wv) != norm(gv):
            diff[cell].append((cid, wv, gv))
bad = sum(map(len, diff.values()))
print(f'{len(wb)} profiles, {total} cell comparisons, {bad} mismatches in {len(diff)} cells')
for cell in sorted(diff, key=lambda c: -len(diff[c])):
    ex = diff[cell]
    print(f'  {cell}: {len(ex)} (workbook fired {fired[cell]}x), e.g. ' +
          ', '.join(f'{c} workbook={w!r} engine={g!r}' for c, w, g in ex[:3]))
silent = [c for c in next(iter(wb.values())) if not fired[c]]
if silent:
    print('never fired in the workbook (add profiles that exercise them):', ' '.join(silent))
