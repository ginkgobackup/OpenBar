from PIL import Image
im = Image.open(r'C:\Users\tdgol\.workbuddy\clipboard-images\clipboard-2026-12-08T06-50-43-705Z-2aa692aa.png').convert('RGB')
W, H = im.size
px = im.load()
x0, x1 = 120, 1100
n = len(range(x0, x1, 2))
print('rows with a line-like run (>=18% of the row darker than paper)')
for y in range(H):
    hits, cols = 0, {}
    for x in range(x0, x1, 2):
        r, g, b = px[x, y]
        if r > 235 and g > 235 and b > 235:
            continue
        hits += 1
        k = (r//16*16, g//16*16, b//16*16)
        cols[k] = cols.get(k, 0) + 1
    if hits >= n*0.18:
        top = max(cols.items(), key=lambda kv: kv[1])
        print(f'y={y:4d} {hits/n:5.2f} colour={top[0]} n={top[1]}')
print()
print('axis tags: rows where x=1200..1280 is a solid block')
for y in range(H):
    r, g, b = px[1210, y]
    if not (r > 235 and g > 235 and b > 235):
        print(f'y={y:4d} at x=1210 colour=({r},{g},{b})')
