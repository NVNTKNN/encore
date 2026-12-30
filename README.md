<p align="center"><img src="logo/brand/encore-dark.png" alt="Encore: one more song, one more game" width="820"></p>

Encore turns a [TrimUI Brick](https://www.trimui.com) into a game console and a music player, with the side switch between them. It starts at power-on and runs on top of [NextUI](https://github.com/LoveRetro/NextUI), which still does the emulating.

| Switch one way: games | Switch the other way: music |
|---|---|
| <img src="docs/games.png" width="360"> | <img src="docs/music.png" width="360"> |
| Take one from the shelves, or be surprised. | A tape deck. Every song is a new cassette, in the colours of its album. |

[The 40-second film](demo/brick-two-modes.mp4), with the look of the first versions

## Games

- **A** plays, **Right** shows another, **L2/R2** change the genre, **Start** opens the shelves and goes back again. **Y** opens the timeline.
- **Select** goes round the three: a suggestion, the shelves, the timeline.
- **Every game is the thing it was sold as**, with its own cover on it: a jewel case and a disc, a carton and a cartridge, a floppy disk, an arcade board. Stop on one, and what is inside comes out.

<img src="docs/shelves.jpg" width="820" alt="A suggestion and three shelves of games in their boxes">

- **The timeline** has every game by the year it came out, on a screen of its time: a black and white television, a green monitor, a colour television, an early colour LCD and a flat screen. **Up/Down** go through the years, **Left/Right** through the games, **L2/R2** change the screen.

<img src="docs/timeline.jpg" width="820" alt="The start screen and the timeline on its five screens">

- It suggests the games on your card. `games.txt` has a line of text for about a hundred of them; if 20 or more of those exact files are on the card, only they are suggested.

## Music

- Plays FLAC and MP3 from `Music/<artist>/<album (year)>/<NN - song>`, with `cover.jpg`, `.png` or `.bmp` in each album folder.
- **Select** opens the tape deck. Tap **Left/Right** for 5 seconds, hold to wind, double-tap for the next song.
- **Up/Down** on the tape deck is the previous or next song, **L1/R1** the previous or next album.
- **L2** turns shuffle on or off, **R2** loops everything or just this song. **X** shuffles the whole card. They are remembered.
- Bluetooth and Wi-Fi settings are inside, so the music keeps playing.
- After a minute without a button, a dim clock.

## Podcasts

**Y** goes from the albums to the podcasts and back.

- **Recommended shows** stand after your own: business, economy and ideas, many of them from India. **A** adds the one in front.
- **Add any other show:** press **L2** and scan the code. Your phone, on the same Wi-Fi, opens a page that the Brick itself serves; no computer is needed. It suggests shows while you type and forgives typos. It works while the code is on the screen, and searching needs the internet.
- **To hear anywhere:** on Wi-Fi, the three newest episodes of each show you have not heard are downloaded. Shows that are meant to be heard in order go on after the last one you heard. **A** on a pale episode downloads that one too.
- New episodes are looked for every three hours while music mode is open, or with **X**. Episodes you have finished are deleted at the next look.
- Each episode goes on where you left it. Files are in `Podcasts/<show>` on the card; 1 GB of the card always stays free.
- **From Apple Podcasts on a Mac:** `python3 tools/apple-podcasts.py` copies the shows you follow, what you have heard and how far you got, to a Brick on a USB cable (with `adb`) or to its card. It goes one way: Apple gives other apps no way to send anything back. A show you take off the Brick stays off.

## Headphones

- **USB-C, in the top port:** volume and the middle button work. Once is play or pause, twice next, three times previous.
- **Sound tuning** (`tune.go`): Apple's EarPods over USB-C, and the Sony WH-1000XM5 on the cable with [oratory1990](https://www.reddit.com/r/oratory1990/)'s settings. The Brick cannot tell what is in the round socket, so the XM5 tuning is only used if there is a file `.userdata/shared/pick/xm5.txt`. The EarPods tuning is made from the measurements in [AutoEq](https://github.com/jaakkopasanen/AutoEq).
- **Bluetooth** headphones are let go after a minute of silence, and fetched again on play.

## Install

**New Brick, or never installed anything on it? Follow [SETUP.md](SETUP.md)**, from an empty card to Encore at power-on.

If you already have NextUI (tried on 6.14.0 and 6.15.0):

1. Download the zip from [Releases](https://github.com/NVNTKNN/encore/releases/latest) and unpack it.
2. Copy `Encore.pak` and `Encore at Power-On.pak` into `Tools/tg5040` on the card. Copy the two folders in; do not replace `Tools` itself.
3. On the Brick, open **Tools > Settings > FN switch** and set **Volume when toggled** to **Unchanged**. Otherwise the side switch mutes the music.
4. Open **Tools > Encore**. To have it open at power-on, start **Encore at Power-On** once. Start it again to undo that.

## Build

`./release.sh <version>` makes the zip in `dist/`. It needs Go.

## Tests

`go test -run 'StrangerCard|NoMusic|CoverJPG' .` works anywhere. The rest are written for one person's card: `PICK_ROOT=<a copy of the card> go test .` The copy needs `Roms`, `Music`, `Collections`, `Emus` and `.userdata/shared`; empty files are enough for the games.

## Licence

The code is [MIT](LICENSE). Other people's work in here is listed in [NOTICE.md](NOTICE.md).

## The pictures

All made by scripts, with Blender: the tape deck in `deck/`, the logo in `logo/brand/`, the boot picture in `logo/`, the boxes and cartridges in `media/`, the film in `demo/source/`.
