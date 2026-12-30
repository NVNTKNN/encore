# Turns the pictures from scene.py into the ones the Brick uses. Each pair becomes one:
# colour = light + cassette * veil, with the light in red, green and blue and the veil in alpha.
# python3 mix.py <folder with the renders>
import sys, os, subprocess
import numpy as np
from PIL import Image
src, out = sys.argv[1], os.path.dirname(os.path.abspath(__file__))
X0, Y0, X1, Y1 = 150, 0, 874, 470             # zone in deck.go
def read(name, w):                            # PIL would drop to 8 bits
    b = subprocess.run(["ffmpeg", "-loglevel", "error", "-i", f"{src}/{name}.png", "-f", "rawvideo", "-pix_fmt", "rgb48le", "-"], capture_output=True, check=True).stdout
    return np.frombuffer(b, "<u2").reshape(-1, w, 3) / 65535
def save(a, name): Image.fromarray(np.round(a * 255).astype("uint8"), "RGB").save(f"{out}/{name}.png", optimize=True)
plate = read("plate-up", 1024)
save(plate, "plate"); save(read("plate-down", 1024), "keys")
# at its edges a picture of the door goes over into the plate
h, w = Y1 - Y0, X1 - X0
near = np.minimum(np.minimum(np.arange(w), np.arange(w)[::-1])[None, :], np.arange(h)[::-1][:, None])
own = np.clip(near / 12, 0, 1)[..., None]
under = plate[Y0:Y1, X0:X1]
poses = []
for n in range(30):
    black, white = (read(f"{n:02d}-{k}", w) for k in ("black", "white"))
    light = np.round((black * own + under * (1 - own)) * 255)
    veil = np.round((white - black).mean(-1) * 255 * own[..., 0])
    veil = np.minimum(veil, 255 - light.max(-1))
    veil[veil < 3] = 0                        # noise
    Image.fromarray(np.dstack([light, veil]).astype("uint8"), "RGBA").save(f"{out}/{n:02d}.png", optimize=True)
    poses.append(open(f"{src}/{n:02d}.txt").read())
open(out + "/poses.txt", "w").write("\n".join(poses) + "\n")
