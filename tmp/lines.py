from PIL import Image
im = Image.open(r'C:\Users\tdgol\.workbuddy\clipboard-images\clipboard-2026-12-08T06-50-43-705Z-2aa692aa.png').convert('RGB')
W, H = im.size
px = im.load()
x0, x1 = 120, 1100          # inside the plot, clear of the tags on the right
rows = []
for y in range(H):
    hits = 0
    cols = {}
    for x in range(x0, x1, 2):
        r, g, b = px[x, y]
        if r > 235 and g > 235 and b > 235:
            continue
        # ignore candles: they are wide vertical blocks, so sample only where the
        # row is mostly one colour; counting is enough for a first look
        hits += 1
        cols[(r//8*8, g//8*8, b//8*8)] = cols.get((r//8*8, g//8*8, b//8*8), 0) + 1
    if hits > (x1-x0)//2*0.55:
        top = max(cols.items(), key=lambda kv: kv[1])
        rows.append((y, hits, top[0], top[1]))
print('size', W, H, 'scan x', x0, x1)
for y, hits, col, n in rows:
    print(f'y={y:4d} hits={hits:4d} colour={col} n={n}')
