"""One-off: share of BnF reading-class editions whose ISBN exists in Open Library editions.
python3 -I ol_join.py work/fr/bnf.db work/slim.db out.tsv"""
import sqlite3, sys, json, re, collections, time
bnf, slim, out = sys.argv[1:4]
b = sqlite3.connect(f'file:{bnf}?mode=ro', uri=True)
want = {r[0] for r in b.execute('select isbn13 from bnf_isbn')}
print('bnf isbns', len(want), flush=True)
def to13(s):
    s = re.sub(r'[^0-9Xx]', '', s or '')
    if len(s) == 13: return s if s.isdigit() else None
    if len(s) == 10 and s[:9].isdigit():
        x = '978' + s[:9]
        return x + str((10 - sum(int(d) * (1 if i % 2 == 0 else 3) for i, d in enumerate(x)) % 10) % 10)
    return None
o = sqlite3.connect(f'file:{slim}?mode=ro', uri=True)
hit = {}  # isbn13 -> (ol edition id, has pages)
t = time.time(); n = 0
for i13, i10, pages, eid in o.execute('select isbn13, isbn10, pages, id from ed where isbn13 is not null or isbn10 is not null'):
    n += 1
    for col in (i13, i10):
        if not col: continue
        try: vals = json.loads(col)
        except Exception: continue
        for v in vals if isinstance(vals, list) else [vals]:
            k = to13(str(v))
            if k in want and k not in hit:
                hit[k] = (eid, 1 if pages else 0)
    if n % 5000000 == 0: print(n, len(hit), round(time.time() - t), flush=True)
print('ol rows scanned', n, 'matched bnf isbns', len(hit), flush=True)
with open(out, 'w') as f:
    for k, (eid, p) in hit.items(): f.write(f'{k}\t{eid}\t{p}\n')
