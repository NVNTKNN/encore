<p align="center"><img src="logo/brand/encore-dark.png" alt="Encore: one more song, one more game" width="820"></p>

Encore turns a [TrimUI Brick](https://www.trimui.com) into a game console and a music player, with the side switch between them. It starts at power-on and runs on top of [NextUI](https://github.com/LoveRetro/NextUI), which still does the emulating.

| Switch one way: games | Switch the other way: music |
|---|---|
| <img src="docs/games.png" width="360"> | <img src="docs/music.png" width="360"> |
| One game at a time. Play it, or see another. | A tape deck. Every song is a new cassette, in the colours of its album. |

[The 40-second film](demo/brick-two-modes.mp4)

## Games

- **A** plays, **Right** shows another, **L2/R2** change the genre, **Start** opens a shelf of covers.
- The suggestions are in `games.txt`. It is one person's list: change it to suit your card.

## Music

- Plays FLAC and MP3 from `Music/<artist>/<album (year)>/<NN - song>`, with `cover.bmp` in each album folder.
- **Select** opens the tape deck. Tap **Left/Right** for 5 seconds, hold to wind, double-tap for the next song.
- Bluetooth and Wi-Fi settings are inside, so the music keeps playing.
- After a minute without a button, a dim clock.

## Headphones

- **USB-C, in the top port:** volume and the middle button work. Once is play or pause, twice next, three times previous.
- **Sound tuning** (`tune.go`): Apple's EarPods over USB-C, and anything in the round socket is treated as a Sony WH-1000XM5, with [oratory1990](https://www.reddit.com/r/oratory1990/)'s settings. Change that if yours are different. The EarPods tuning is made from the measurements in [AutoEq](https://github.com/jaakkopasanen/AutoEq).
- **Bluetooth** headphones are let go after a minute of silence, and fetched again on play.

## Build and install

For a Brick with NextUI 6.14.0. Not tried on anything else.

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "Pick a Game.pak/pick" .
```

1. Copy `Pick a Game.pak` to `Tools/tg5040/` on the card.
2. Copy `auto.sh` to `.userdata/tg5040/auto.sh`. If you already have one, add its line to yours.

To go back to the normal NextUI start, delete `auto.sh`.

## Tests

`PICK_ROOT=<a copy of the card> go test .` The copy needs `Roms`, `Music`, `Collections`, `Emus` and `.userdata/shared`; empty files are enough for the games.

## Licence

The code is [MIT](LICENSE). Other people's work in here is listed in [NOTICE.md](NOTICE.md).

## The pictures

All made by scripts, with Blender: the tape deck in `deck/`, the logo in `logo/brand/`, the boot picture in `logo/`, the film in `demo/source/`.
