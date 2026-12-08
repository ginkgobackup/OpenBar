from PIL import Image
im = Image.open(r'C:\Users\tdgol\.workbuddy\clipboard-images\clipboard-2026-12-08T06-50-43-705Z-2aa692aa.png').convert('RGB')
px = im.load()
# left of the tags: x 120..900, where no tag or axis sits
x0, x1 = 120, 900
n = len(range(x0, x1, 2))
print('rows with a line left of the tags (x 120..900)')
for y in range(im.size[1]):
    hits, cols = 0, {}
    for x in range(x0, x1, 2):
        r, g, b = px[x, y]
        if r > 235 and g > 235 and b > 235:
            continue
        hits += 1
        k = (r//16*16, g//16*16, b//16*16)
        cols[k] = cols.get(k, 0) + 1
    if hits >= n*0.25:
        top = max(cols.items(), key=lambda kv: kv[1])
        print(f'y={y:4d} {hits/n:5.2f} colour={top[0]}')
