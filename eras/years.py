# Makes years.txt: which year each game came out.
# python3 years.py <folder with the .dat files of libretro-database/metadat/releaseyear>
# years.txt is taken from https://github.com/libretro/libretro-database and is, like it, CC BY-SA 4.0.
import collections, glob, os, re, sys, unicodedata, urllib.parse
SYSTEMS = {"Atari - 2600": "A2600", "Atari - 5200": "A5200", "Atari - 7800": "A7800", "Atari - Lynx": "LYNX", "Coleco - ColecoVision": "COLECO",
           "Nintendo - Nintendo Entertainment System": "FC", "Nintendo - Family Computer Disk System": "FDS", "Nintendo - Super Nintendo Entertainment System": "SFC",
           "Nintendo - Game Boy": "GB", "Nintendo - Game Boy Color": "GBC", "Nintendo - Game Boy Advance": "GBA", "Nintendo - Nintendo 64": "N64",
           "Nintendo - Nintendo DS": "NDS", "Nintendo - Virtual Boy": "VB", "Sega - Master System - Mark III": "SMS", "Sega - Mega Drive - Genesis": "MD",
           "Sega - Game Gear": "GG", "Sega - 32X": "32X", "Sega - SG-1000": "SG1000", "NEC - PC Engine - TurboGrafx 16": "PCE", "NEC - PC Engine CD - TurboGrafx-CD": "PCECD",
           "SNK - Neo Geo Pocket": "NGP", "SNK - Neo Geo Pocket Color": "NGPC", "Bandai - WonderSwan": "WS", "Bandai - WonderSwan Color": "WSC",
           "Sony - PlayStation Portable": "PSP", "Microsoft - MSX": "MSX", "Microsoft - MSX2": "MSX2"}
def key(t):      # the same as yearKey in eras.go
    t = unicodedata.normalize("NFKD", t).encode("ascii", "ignore").decode().lower()
    t = re.sub(r"\s*[\(\[].*", "", re.sub(r"^(\d{3} |\d+\) )", "", t)).split(" ~ ")[0]
    t = re.sub(r"^rpg ", "", t)
    t = re.sub(r"^(the|a|an) ", "", re.sub(r"^(.*), (the|a|an)\b", r"\1", t))
    return re.sub(r"[^a-z0-9]", "", t.replace("&", "and"))
if __name__ == "__main__":
    years = collections.defaultdict(dict)
    for f in glob.glob(sys.argv[1] + "/*.dat"):
        s = SYSTEMS.get(urllib.parse.unquote(os.path.basename(f))[:-4])
        for name, y in re.findall(r'comment "(.*?)"\s+releaseyear "?(\d{4})', open(f, errors="replace").read()):
            k, y = key(name), int(y)
            if s and k and 1970 < y < 2030: years[s][k] = min(y, years[s].get(k, 9999))
    with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "years.txt"), "w") as o:
        for s in sorted(years):
            print("#" + s, file=o)
            for k, y in sorted(years[s].items()): print(y, k, file=o)
    print(sum(map(len, years.values())))
