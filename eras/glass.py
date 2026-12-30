# Turns the pictures that screens.py made into what Encore lays over its own picture.
# python3 glass.py <folder with set<N>.png and hole<N>.png>      writes set1.png ... set5.png beside this file
# In each, red, green and blue are its own light (the cabinet, and the room mirrored in the glass),
# and alpha is how much of the picture behind shows through: the lines of a tube and the dots of an
# early LCD are in there too.
import os, sys
import numpy as np
from PIL import Image
src, here = sys.argv[1], os.path.dirname(os.path.abspath(__file__))
H, W = 768, 1024
yy, xx = np.mgrid[0:H, 0:W]
def blur(a, r):
    p = int(r * 3); a = np.pad(a, ((p, p), (p, p), (0, 0)), "symmetric"); h, w = a.shape[:2]
    k = np.exp(-2 * (np.pi * r) ** 2 * (np.fft.fftfreq(h)[:, None] ** 2 + np.fft.rfftfreq(w)[None] ** 2))
    return np.fft.irfft2(np.fft.rfft2(a, axes=(0, 1)) * k[..., None], (h, w), axes=(0, 1))[p:h - p, p:w - p]
corner = 1 - .20 * (((xx - 512) / 500) ** 2 + ((yy - 343) / 330) ** 2)
line = np.cos(yy * 2 * np.pi / 4)
dots = (xx % 3 == 2) | (yy % 3 == 2)
#      how much shows through         light of its own   mirror  colour on the cabinet, how much
SETS = {1: ((.82 + .18 * line) * corner, 0,              .42, (.16, .17, .19), .9),
        2: ((.74 + .26 * line) * corner, 0,              .36, (.02, .12, .04), 1.1),
        3: ((.88 + .12 * line) * corner, 0,              .34, (.10, .12, .34), 1.5),
        4: (np.where(dots, .67, .93),    dots * .115,    .20, (.7, .72, .68), .25),
        5: (np.ones((H, W)),             0,              .10, (.9, .93, .96), .12)}
for n, (shows, own, mirror, colour, much) in SETS.items():
    pic = np.asarray(Image.open(f"{src}/set{n}.png").convert("RGB")).astype(float) / 255
    hole = np.asarray(Image.open(f"{src}/hole{n}.png").convert("L")).astype(float) / 255
    m = hole[..., None]
    room = pic if n < 4 else np.repeat(pic.mean(2, keepdims=True), 3, 2)
    room = np.minimum(room, .62) ** 1.5 * mirror
    glow = m * np.array(colour); glow = blur(glow, 26) * .55 + blur(glow, 70) * .45
    cabinet = pic * (1 + glow * much)
    inside = room + (np.asarray(own)[..., None] if n == 4 else 0)
    rgb = cabinet * (1 - m) + inside * m
    alpha = shows * (1 - room.mean(2)) * hole
    alpha = np.minimum(alpha, 1 - np.where(hole > 0, rgb.max(2), 0)).clip(0, 1)
    out = np.dstack([(rgb.clip(0, 1) * 255).astype("uint8"), (alpha * 254).astype("uint8")])
    Image.fromarray(out, "RGBA").save(f"{here}/set{n}.png", optimize=True)
    print(n, os.path.getsize(f"{here}/set{n}.png"))
