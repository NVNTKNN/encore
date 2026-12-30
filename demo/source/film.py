# Puts the recorded screen and lights on the rendered Brick: python3 film.py [frame,frame,...]  (all frames without a list)
import json, subprocess, sys, numpy as np, torch
import torch.nn.functional as F
from PIL import Image, ImageDraw, ImageFont
B, D = "../brick/final/", "../demo/out/"
dev = "mps"; FPS = 60; OW, OH = 1080, 1350
def exr(n):
    w, h = map(int, subprocess.check_output(["ffprobe", "-v", "error", "-show_entries", "stream=width,height", "-of", "csv=p=0", B + n + ".exr"]).decode().strip().strip(",").split(","))
    b = subprocess.check_output(["ffmpeg", "-loglevel", "error", "-i", B + n + ".exr", "-f", "rawvideo", "-pix_fmt", "gbrpf32le", "-"])
    return torch.from_numpy(np.frombuffer(b, "<f4").reshape(3, h, w)[[2, 0, 1]].copy()).to(dev, torch.float16)
keys = json.load(open(D + "keys.json"))
leds = [l.split() for l in open(D + "leds.txt")]
N = len(leds); T = N / FPS
when = lambda k: [e["t"] for e in keys if e["key"] == k and e["down"]]
flips = [(e["t"], 1 if e["key"] == "MUSIC" else 0) for e in keys if e["key"] in ("MUSIC", "GAMES")]

view = {}
for v in ("front", "close"):
    c = np.array(list(map(float, open(B + v + ".txt").read().split()))).reshape(4, 2)
    A = []                                                  # picture place -> screen place, 0..1
    for (x, y), (u, w) in zip(c, ((0, 0), (1, 0), (1, 1), (0, 1))):
        A += [[x, y, 1, 0, 0, 0, -u * x, -u * y, u], [0, 0, 0, x, y, 1, -w * x, -w * y, w]]
    A = np.array(A); H = np.append(np.linalg.solve(A[:, :8], A[:, 8]), 1).reshape(3, 3)
    side = [np.linalg.norm(c[1] - c[0]), np.linalg.norm(c[3] - c[0])]
    base = exr(v)
    view[v] = dict(H=torch.tensor(H, dtype=torch.float32, device=dev), side=side, base=base, size=(base.shape[2], base.shape[1]),
                   lights=torch.stack([exr(f"{v}-light-{i:02d}") for i in range(14)]), spill=exr(v + "-light-screen"))
slides = torch.stack([view["close"]["base"]] + [exr(f"close-{i}") for i in range(1, 7)])
down = {k: exr("key-" + k) - view["front"]["base"] for k in ("A", "B", "START", "LEFT", "RIGHT", "UP", "DOWN")}

ease = lambda x: (lambda x: x * x * x * (x * (6 * x - 15) + 10))(min(max(x, 0), 1))
start = when("START")[0]; play = when("A")[1]; back = when("B")
# time, zoom, top of the picture in the big render
path = [(0, 1, 0), (1.2, 1, 0), (3.2, 1.36, 108), (start - 1.1, 1.36, 108), (start - .3, 1.12, 90), (start + .5, 1.12, 90), (start + 1.5, 1.36, 108),
        (play - .3, 1.36, 108), (play + .9, 1.5, 118), (back[1] - .2, 1.5, 118), (back[1] + .8, 1.36, 108), (flips[1][0], 1.36, 108), (T - 3.0, 1.36, 108), (T - 1.3, 1, 0), (T + 9, 1, 0)]
def camera(t):
    for (a, z0, y0), (b, z1, y1) in zip(path, path[1:]):
        if a <= t <= b: k = ease((t - a) / (b - a)); return z0 + (z1 - z0) * k, y0 + (y1 - y0) * k
cut = [(t - .85, t + (1.25 if m else 1.15)) for t, m in flips]

R = when("RIGHT"); L = when("LEFT"); A = when("A"); Dn = when("DOWN")
says = [(.35, 3.1, "", "My TrimUI Brick, new start screen"), (3.3, when("R2")[0] - .35, "→", "Not this one? Next game"),
        (when("R2")[0] - .35, start - .6, "R2", "Change genre"), (start - .5, cut[0][0], "START", "Browse them all"),
        (cut[0][0], flips[0][0] + .2, "", "Now flip the side switch…"), (flips[0][0] + .25, cut[0][1] + .8, "", "…it's a music player"),
        (A[0] - 1.9, A[1] - .1, "A", "Pick an album, then a song"), (A[1] + .3, Dn[-1] - .5, "", "It plays on a tape deck"),
        (Dn[-1] - .4, R[-2] - .5, "↓", "Next song, next tape"), (R[-2] - .4, L[-2] - .4, "→", "Hold to fast-forward"), (L[-2] - .3, back[1] - .4, "←←", "Double tap: previous song"),
        (back[1] - .3, cut[1][0], "B", "Back to the songs, still playing"), (cut[1][0], flips[1][0] + .2, "", "Flip it back…"), (flips[1][0] + .25, T - .25, "", "…and play a game")]
fm = lambda s, w: (lambda f: (f.set_variation_by_axes(w), f)[1])(ImageFont.truetype("/System/Library/Fonts/SFNS.ttf", s))
try: big, chip = ImageFont.truetype("/System/Library/Fonts/HelveticaNeue.ttc", 50, index=10), ImageFont.truetype("/System/Library/Fonts/HelveticaNeue.ttc", 38, index=1)
except OSError: big = chip = ImageFont.truetype("/System/Library/Fonts/Helvetica.ttc", 48)
def arrows(d, s, x, y, c):
    for i, ch in enumerate(s):
        cx = x + i * 34; r = 13
        p = {"→": ((-r, -r), (r, 0), (-r, r)), "←": ((r, -r), (-r, 0), (r, r)), "↓": ((-r, -r), (r, -r), (0, r)), "↑": ((-r, r), (r, r), (0, -r))}[ch]
        d.polygon([(cx + a, y + b) for a, b in p], fill=c)
def plate(key, text):
    s = 2; im = Image.new("RGBA", (OW, 100)); d = ImageDraw.Draw(im)
    tw = d.textlength(text, big); arrow = key and key[0] in "→←↓↑"
    kw = 0 if not key else max(62, (34 * len(key) + 30) if arrow else d.textlength(key, chip) + 36)
    w = tw + (kw + 20 if key else 0) + 68; x = (OW - w) / 2
    d.rounded_rectangle((x, 4, x + w, 96), 30, fill=(8, 8, 10, 214))
    x += 34
    if key:
        d.rounded_rectangle((x, 21, x + kw, 79), 15, fill=(245, 243, 238, 255))
        if arrow: arrows(d, key, x + kw / 2 - 17 * (len(key) - 1), 50, (20, 20, 22, 255))
        else: d.text((x + kw / 2, 50), key, (20, 20, 22, 255), chip, "mm")
        x += kw + 20
    d.text((x, 50), text, (255, 255, 255, 255), big, "lm")
    return torch.from_numpy(np.array(im)).to(dev, torch.float32).permute(2, 0, 1) / 255
says = [(a, b, plate(k, s)) for a, b, k, s in says]

yy, xx = torch.meshgrid(torch.arange(OH, device=dev, dtype=torch.float32) + .5, torch.arange(OW, device=dev, dtype=torch.float32) + .5, indexing="ij")
lin = lambda x: torch.where(x <= .04045, x / 12.92, ((x + .055) / 1.055) ** 2.4)
srgb = lambda x: torch.where(x <= .0031308, x * 12.92, 1.055 * x.clamp(min=1e-6) ** (1 / 2.4) - .055)
def blur(x, k, n):
    s = F.interpolate(F.avg_pool2d(x[None], k), scale_factor=1, mode="nearest")
    g = torch.exp(-(torch.arange(-n, n + 1, device=dev, dtype=torch.float32) / (n / 2.2)) ** 2); g /= g.sum(); s = s.float()
    s = F.conv2d(F.pad(s.transpose(0, 1), (n, n, 0, 0), mode="replicate"), g[None, None, None]); s = F.conv2d(F.pad(s, (0, 0, n, n), mode="replicate"), g[None, None, :, None])
    return F.interpolate(s.transpose(0, 1), size=(OH, OW), mode="bilinear", align_corners=False)[0]
glow = [np.zeros((14, 3))]
def frame(n, scr):
    t = n / FPS; v = "front"
    for a, b in cut:
        if a <= t < b: v = "close"; push = (t - a) / (b - a)
    V = view[v]; W, HH = V["size"]
    if v == "front": z, top = camera(t); sc = W / OW / z; x0, y0 = (W - OW * sc) / 2, min(top, HH - OH * sc)
    else: z = 1.0 + .10 * push; sc = W / OW / z; x0, y0 = (W - OW * sc) * .72, (HH - OH * sc) * .35
    X, Y = x0 + xx * sc, y0 + yy * sc
    grid = torch.stack((X / W * 2 - 1, Y / HH * 2 - 1), -1)[None]
    pick = lambda im: F.grid_sample(im[None].float(), grid, mode="bilinear", align_corners=False, padding_mode="border")[0]
    base = V["base"]
    if v == "close":
        k = 0.0
        for ft, m in flips:
            q = ease((t - ft) / .13); k = q if m and t >= ft else (1 - q if not m and t >= ft else k)
        i = min(int(k * 6), 5); f = k * 6 - i; base = slides[i] * (1 - f) + slides[i + 1] * f
    else:
        for i, e in enumerate(keys):
            if e["down"] and e["key"] in down:
                up = next((q["t"] for q in keys[i + 1:] if q["key"] == e["key"] and not q["down"]), t)
                k = min(ease((t - e["t"] + .03) / .05), 1 - ease((t - up) / .07))
                if k > 0: base = base + down[e["key"]] * k
    c = torch.tensor(glow[n], dtype=torch.float16, device=dev)
    lights = pick(torch.einsum("nchw,nc->chw", V["lights"], c)) * 2.3
    s = lin(torch.from_numpy(np.frombuffer(scr, np.uint8).reshape(768, 1024, 3).copy()).to(dev).permute(2, 0, 1).float() / 255)
    q = torch.stack((X, Y, torch.ones_like(X)), -1) @ V["H"].T; u, w = q[..., 0] / q[..., 2], q[..., 1] / q[..., 2]
    edge = lambda p, px: ((.5 - (p - .5).abs()) * px / sc + .5).clamp(0, 1)
    mask = edge(u, V["side"][0]) * edge(w, V["side"][1]) * (q[..., 2] > 0)
    if v == "close": m = F.avg_pool2d(s[None], 2)[0]
    else: m = s
    pic = F.grid_sample(m[None], torch.stack((u * 2 - 1, w * 2 - 1), -1)[None], mode="bilinear", align_corners=False, padding_mode="border")[0]
    mean = s.mean((1, 2))[:, None, None]
    out = pick(base) * .56 + lights + pick(V["spill"]) * mean * .55
    out = out * (1 - mask) + (pic * .97 + .002) * mask
    hot = lights.clamp(0, 3) * (1 - mask) + pic * mask * .22
    out = out + blur(hot, 6, 22) * .16
    over = (out - .75).clamp(min=0); out = torch.where(out > .75, .75 + .25 * (1 - torch.exp(-over * 4)), out)
    out = srgb(out.clamp(0, 1))
    for a, b, p in says:
        if a <= t < b:
            k = min(ease((t - a) / .22), ease((b - t) / .16)); y = 1196 + int((1 - ease((t - a) / .28)) * 16)
            al = p[3:] * k; out[:, y:y + 100] = out[:, y:y + 100] * (1 - al) + p[:3] * al
    out = out * min(1, ease(t / .35) + 0) * ease((T - t) / .3 + .02)
    return (out * 255 + torch.rand_like(out) * .9).clamp(0, 255).to(torch.uint8).permute(1, 2, 0).cpu().numpy().tobytes()

raw = [np.array([[int(c[i:i + 2], 16) / 255 for i in (0, 2, 4)] for c in l[:14]]) for l in leds]
glow = []; g = raw[0]
for r in raw: g = g + (r - g) * .45; glow.append(g)         # what an eye sees of lights that change 16 times a second
if __name__ == "__main__":
    only = [int(float(a) * FPS) for a in sys.argv[1].split(",")] if len(sys.argv) > 1 else None
    src = subprocess.Popen(["ffmpeg", "-loglevel", "error", "-i", D + "screen.mkv", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"], stdout=subprocess.PIPE, bufsize=1 << 24)
    dst = None if only else subprocess.Popen(["ffmpeg", "-loglevel", "error", "-y", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{OW}x{OH}", "-r", str(FPS), "-i", "-",
        "-vf", "scale=out_color_matrix=bt709:out_range=tv", "-c:v", "libx264", "-preset", "medium", "-crf", "17", "-pix_fmt", "yuv420p", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "picture.mp4"], stdin=subprocess.PIPE)
    shots = []
    for n in range(N):
        b = src.stdout.read(1024 * 768 * 3)
        if len(b) < 1024 * 768 * 3: break
        if only is None: dst.stdin.write(frame(n, b))
        elif n in only: shots.append(Image.frombytes("RGB", (OW, OH), frame(n, b)))
        if only and n >= max(only): break
    src.kill()
    if dst: dst.stdin.close(); dst.wait()
    else:
        k = min(5, len(shots)); w, h = (540, 675) if len(shots) > 2 else (1080, 1350)
        s = Image.new("RGB", (w * k, h * -(-len(shots) // k)))
        for i, im in enumerate(shots): s.paste(im.resize((w, h), 3), (w * (i % k), h * (i // k)))
        s.save("../sheet.png")
