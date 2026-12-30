# The film's sound: the tunes as the app played them, a game tune under the games part, and key and door noises.
import json, wave, numpy as np
R = 48000; D = "../demo/out/"
keys = json.load(open(D + "keys.json")); N = sum(1 for _ in open(D + "leds.txt")); n = N * R // 60
pcm = lambda f: np.fromfile(f, "<i2").reshape(-1, 2).astype(float) / 32768
app, game = pcm(D + "app.pcm"), pcm(D + "game.pcm")
out = np.zeros((n, 2)); m = min(n, len(app)); out[:m] += app[:m] * .85
t = np.arange(n) / R; flip = [e["t"] for e in keys if e["key"] in ("MUSIC", "GAMES")]
g = np.zeros((n, 2)); on, slow = 1.9, .55
pos = np.zeros(n); rate = np.where((t >= on) & (t < flip[0]), 1.0, np.where((t >= flip[0]) & (t < flip[0] + slow), 1 - (t - flip[0]) / slow, 0))   # the tune runs down at the flip
i0 = int((flip[1] + .35) * R); rate[i0:] = 1; pos = np.cumsum(rate); pos[i0:] = pos[i0:] - pos[i0] + int(27.83 * R)
i = np.clip(pos.astype(int), 0, len(game) - 2); f = (pos - i)[:, None]; g = (game[i] * (1 - f) + game[i + 1] * f) * (rate > 0)[:, None]
fade = np.clip((t - on) / .4, 0, 1) * np.where(t > flip[1], np.clip((t - flip[1] - .35) / .15, 0, 1), 1) * np.clip((n / R - t) / .9, 0, 1)
out += g * fade[:, None] * .62
rng = np.random.default_rng(1)
def knock(at, freq, d, g, hiss=.5):
    k = int(d * R); x = np.arange(k) / R; w = rng.standard_normal(k); w = np.convolve(w, np.ones(5) / 5, "same")
    s = (np.sin(2 * np.pi * freq * x) * np.exp(-x / (d / 6)) + hiss * w * np.exp(-x / (d / 14))) * np.minimum(x / .0006, 1) * g; j = int(at * R)
    if 0 <= j < n: s = s[:n - j]; out[j:j + len(s)] += s[:, None]
deck = False
for e in keys:
    if e["key"] in ("MUSIC", "GAMES"): knock(e["t"] + .01, 900, .05, .30, 1.2); knock(e["t"] + .11, 420, .09, .55, .9); deck = False
    else: knock(e["t"], 1350 if e["down"] else 1900, .035, .13 if e["down"] else .06, 1.0)
plays = [e["t"] for e in keys if e["down"] and e["key"] == "A"][1]
for at in [plays + .50] + [e["t"] + .08 for e in keys if e["down"] and e["key"] == "DOWN" and plays < e["t"] < flip[1]] + [[e["t"] for e in keys if e["down"] and e["key"] == "LEFT"][1] + .08]:
    if at == plays + .50: knock(at, 150, .16, .4, .8); continue
    knock(at, 230, .12, .32, .9); knock(at + .52, 520, .07, .16, 1.2); knock(at + 1.08, 150, .16, .45, .9)      # door opens, tape drops in, door shuts
w = [e for e in keys if e["key"] == "RIGHT" and plays < e["t"] < flip[1]]
a, b = int((w[0]["t"] + .3) * R), int(w[1]["t"] * R); x = np.arange(b - a) / R; h = np.convolve(rng.standard_normal(b - a), np.ones(9) / 9, "same")
out[a:b] += ((h * .10 + .03 * np.sin(2 * np.pi * np.cumsum(380 + 260 * np.minimum(x / .5, 1)) / R)) * np.minimum(np.minimum(x / .12, (b - a) / R / 1 - x) / .12, 1).clip(0, 1))[:, None]
out = np.tanh(out * 1.05)
f = wave.open("sound.wav", "wb"); f.setnchannels(2); f.setsampwidth(2); f.setframerate(R); f.writeframes((out * 32000).astype("<i2").tobytes()); f.close()
r = lambda a, b: 20 * np.log10(np.sqrt((out[int(a * R):int(b * R)] ** 2).mean()) + 1e-9)
print("loudness each 2 s:", [round(r(a, a + 2)) for a in range(0, int(n / R) - 1, 2)], "app sound after the flip back:", round(20 * np.log10(np.sqrt((app[int((flip[1] + .5) * R):] ** 2).mean()) + 1e-9) if m > (flip[1] + .5) * R else -99))
