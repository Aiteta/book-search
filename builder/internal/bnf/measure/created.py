"""One-off: count retro records by creation date (100 $a[:8]). python3 -I created.py FILES..."""
import sys, re, collections
c = collections.Counter(); n = 0
for p in sys.argv[1:]:
    for raw in open(p, 'rb').read().split(b'\x1d'):
        if len(raw) < 24: continue
        n += 1
        m = re.search(rb'\x1ea([0-9]{8})[a-z ]', raw[int(raw[12:17]) - 1:]) if raw[12:17].isdigit() else None
        # find field 100 via directory
        base = int(raw[12:17]); d = raw[24:base - 1]; cr = None
        for i in range(0, len(d), 12):
            if d[i:i+3] == b'100':
                ln = int(d[i+3:i+7]); st = int(d[i+7:i+12]); v = raw[base+st:base+st+ln]
                j = v.find(b'\x1fa'); cr = v[j+2:j+10].decode() if j >= 0 else None
                break
        if not cr: c['none'] += 1
        elif cr < '20000101': c['<2000'] += 1
        elif '20150101' <= cr < '20250101': c['2015-2024'] += 1
        elif cr >= '20250101': c['>=2025'] += 1
        else: c['2000-2014'] += 1
print(n, dict(c))
