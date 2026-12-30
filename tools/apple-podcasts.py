#!/usr/bin/env python3
"""Copies your shows, and how far you got, from the Podcasts app on a Mac to Encore on a Brick.

    python3 tools/apple-podcasts.py              the Brick on a USB cable (needs adb)
    python3 tools/apple-podcasts.py /Volumes/X   the Brick's card in this Mac

It only reads the app's own library, and sends nothing anywhere else. Terminal may have to be
allowed to: System Settings > Privacy & Security > Full Disk Access.
"""
import json, os, pathlib, sqlite3, subprocess, sys, tempfile

LIBRARY = "~/Library/Group Containers/243LU875E5.groups.com.apple.podcasts/Documents/MTLibrary.sqlite"
SINCE_1970 = 978307200  # Apple counts from 2001
HEARD, PARTLY = 0, 1


def read():
    db = sqlite3.connect(f"file:{os.path.expanduser(LIBRARY)}?mode=ro", uri=True)
    shows = [{"Title": t, "By": by or "", "Feed": feed} for t, by, feed in db.execute(
        "select ZTITLE, ZAUTHOR, ZFEEDURL from ZMTPODCAST where ZSUBSCRIBED = 1 and ZFEEDURL is not null")]
    episodes = {}
    for guid, state, pos, played, changed in db.execute(
            """select e.ZGUID, e.ZPLAYSTATE, e.ZPLAYHEAD, e.ZLASTDATEPLAYED, e.ZPLAYSTATELASTMODIFIEDDATE
               from ZMTEPISODE e join ZMTPODCAST p on e.ZPODCAST = p.Z_PK
               where p.ZSUBSCRIBED = 1 and e.ZGUID is not null and e.ZPLAYSTATE in (0, 1)"""):
        when = max(played or 0, changed or 0)
        episodes[guid] = {"Done": state == HEARD, "Pos": round(pos or 0, 1) if state == PARTLY else 0,
                          "At": int(when + SINCE_1970) if when else 1}
    return {"Shows": shows, "Episodes": episodes}


def main():
    try:
        found = read()
    except sqlite3.Error as e:
        sys.exit(f"Could not read the Podcasts library ({e}). Is Terminal allowed Full Disk Access?")
    if len(sys.argv) > 1:
        card = pathlib.Path(sys.argv[1])
        if not (card / "Roms").is_dir():
            sys.exit(f"{card} does not look like the Brick's card")
        (card / "Podcasts").mkdir(exist_ok=True)
        (card / "Podcasts/apple.json").write_text(json.dumps(found))
    else:
        with tempfile.TemporaryDirectory() as d:
            f = pathlib.Path(d) / "apple.json"
            f.write_text(json.dumps(found))
            to = "/mnt/SDCARD/Podcasts/apple.json"
            try:
                subprocess.run(["adb", "shell", "mkdir -p /mnt/SDCARD/Podcasts"], check=True, stdin=subprocess.DEVNULL)
                subprocess.run(["adb", "push", str(f), to + ".new"], check=True, stdout=subprocess.DEVNULL)
                subprocess.run(["adb", "shell", f"mv {to}.new {to}"], check=True, stdin=subprocess.DEVNULL)
            except (OSError, subprocess.CalledProcessError):
                sys.exit("The Brick did not answer. Is it on, with its cable in, and is adb installed?")
    print(f"{len(found['Shows'])} shows and {len(found['Episodes'])} episodes you have heard or begun.")


main()
