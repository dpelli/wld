"""Random but realistic soil profiles for the workbook vs engine cross-check.

Usage: python gen_cases.py N SEED OUT [--single]   (--single: at most one redox feature per layer)
"""
import json, random, sys
N, SEED, OUT = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3]
SINGLE = '--single' in sys.argv
random.seed(SEED)
import os
ROOT = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..')
colors = [c['code'] for c in json.load(open(os.path.join(ROOT, 'public/data/munsell.json')))['colors']]
# Colors that drive indicators, weighted up.
hot = ['10YR 2/1','10YR 2/2','10YR 3/1','10YR 3/2','N 2/','N 2.5/','7.5YR 2.5/1','10YR 4/1','10YR 4/2',
       '10YR 5/1','10YR 5/2','10YR 6/1','10YR 6/2','2.5Y 5/2','2.5Y 6/2','5Y 5/1','10Y 5/1','5GY 5/1',
       '10YR 4/6','7.5YR 4/6','7.5YR 5/6','5YR 4/6','10YR 5/6','5YR 3/3','2.5YR 3/4','10YR 3/3','10YR 4/3',
       '10YR 5/4','2.5Y 6/4','10YR 7/1','10YR 8/1']
hot = [c for c in hot if c in colors]
tex = ['Loamy/Clayey','Sandy','Mucky Loam/Clay','Mucky Sand','Muck','Mucky Peat','Peat']
subs = ['LRR R, MLRA 144A','LRR R','LRR K','LRR L','LRR L, MLRA 99','LRR R, MLRA 145','LRR S, MLRA 149B','LRR K, MLRA 57']
def color(): return random.choice(hot) if random.random() < 0.8 else random.choice(colors)
def thick(): return random.choice([0.5, 1, 1, 2, 2, 3, 4, 4, 6, 6, 8, 10, 12, 16])
cases = []
for i in range(N):
    layers, depth, rows = [], 0, 0
    nl = random.choice([1, 2, 2, 3, 3, 3, 4, 4, 5, 6])
    organic_top = random.random() < 0.25
    for j in range(nl):
        t = thick(); top = depth; depth += t
        if organic_top and j == 0:
            tx = random.choice(['Muck','Mucky Peat','Peat'])
        else:
            tx = random.choices(tex, [6, 4, 2, 2, 1, 1, 1])[0]
        nrf = random.choices([0, 1, 2, 3], [4, 4, 2, 1])[0]
        if SINGLE: nrf = min(nrf, 1)
        if rows + max(1, nrf) > 12: break
        rows += max(1, nrf)
        rfs = [{'id': f'r{j}{k}', 'color': color(), 'pct': random.choice([1, 2, 2, 3, 5, 5, 8, 10, 15, 20, 30]),
                'type': random.choices(['C', 'D', 'RM', 'MS'], [6, 2, 1, 1])[0],
                'location': random.choice(['PL', 'M', 'PL/M'])} for k in range(nrf)]
        mpct = 100 - sum(r['pct'] for r in rfs)
        layers.append({'id': f'l{j}', 'depthStart': f'{top:g}', 'depthEnd': f'{depth:g}', 'matrixColor': color(),
                       'matrixPct': str(max(mpct, 1)), 'texture': tx, 'redoxFeatures':
                       [dict(r, pct=str(r['pct'])) for r in rfs]})
    rd = random.choice(['', '', '', '', '6', '10', '12', '16', '20'])
    cases.append({'id': f'c{i:04d}', 'subregion': random.choice(subs), 'restrictiveType': 'Bedrock' if rd else '',
                  'restrictiveDepth': rd, 'marl': random.random() < 0.15, 'c1': random.random() < 0.1, 'layers': layers})
json.dump(cases, open(OUT, 'w'), indent=1)
