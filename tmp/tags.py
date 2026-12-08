from PIL import Image
im = Image.open(r'C:\Users\tdgol\.workbuddy\clipboard-images\clipboard-2026-12-08T06-50-43-705Z-2aa692aa.png').convert('RGB')
W, H = im.size
px = im.load()
print('solid blocks in the axis strip x=1214..1290')
run = []
for y in range(H):
    r, g, b = px[1216, y]
    if not (r > 235 and g > 235 and b > 235):
        run.append((y, (r, g, b)))
    else:
        if len(run) >= 8:
            ys = [p[0] for p in run]
            mid = run[len(run)//2][1]
            print(f'y {ys[0]}..{ys[-1]} colour {mid}')
        run = []
if len(run) >= 8:
    ys = [p[0] for p in run]
    print(f'y {ys[0]}..{ys[-1]} colour {run[len(run)//2][1]}')
