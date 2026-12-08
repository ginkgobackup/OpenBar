from PIL import Image
im = Image.open(r'C:\Users\tdgol\.workbuddy\clipboard-images\clipboard-2026-12-08T06-50-43-705Z-2aa692aa.png').convert('RGB')
W, H = im.size
px = im.load()
# find the price axis: the first x where a long vertical run of non-white starts
print('W,H', W, H)
for x in range(1150, W, 4):
    dark = sum(1 for y in range(0, H, 3) if sum(px[x, y]) < 700)
    print(x, dark)
