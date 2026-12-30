# Setting up a brand new TrimUI Brick

From the box to Encore opening at power-on.

**You need**
- a TrimUI Brick, charged
- a microSD card from a good brand
- a computer with a card reader
- your own games and music. None are included, here or in NextUI

Already have NextUI running? Go to [step 3](#3-add-encore).

## 1. Check the Brick's own firmware

Encore was tried on firmware **1.1.1**, and it plays music with programs that are part of the firmware.

1. Turn the Brick on without your new card.
2. Look at **Settings > System > Device Info > Version**.
3. If it says 1.1.1, go to step 2.

If it is older, update it with TrimUI's own steps:

1. Format a card as **FAT32**. The update does not work from exFAT.
2. Download `TG3040_Brick_firmware_v1.1.1.zip` from [TrimUI's releases](https://github.com/trimui/firmware_brick/releases) and unpack it.
3. Copy `trimui_tg3040.awimg` onto the card, not inside a folder.
4. Charge the Brick, turn it on and put the card in.
5. Hold **Volume −** and press the small **reset** button beside the card slot. Let go of Volume − when the green bar appears.
6. Wait. It restarts by itself. Do not turn it off before that.
7. Delete `trimui_tg3040.awimg` from the card.

## 2. Put NextUI on the card

NextUI is the system Encore runs on. It does the emulating.

**Format the card.** This erases it.
- It must be **FAT32 or exFAT**, with the **Master Boot Record (MBR)** scheme.
- Mac: Disk Utility, **View > Show All Devices**, choose the card itself (the top line), **Erase**, Format **ExFAT**, Scheme **Master Boot Record**.
- Windows: [Rufus](https://rufus.ie), Boot selection **Non bootable**, Partition scheme **MBR**, File system **FAT32** or **exFAT**.

**Copy NextUI.**
1. Download **`NextUI-20261013-0-all.zip`** from [NextUI 6.15.0](https://github.com/LoveRetro/NextUI/releases/tag/v6.15.0). Take the one that ends in `-all`: it has the emulators for more systems.
2. Unpack it.
3. Copy everything inside the unpacked folder to the card, not the folder itself.
4. Leave **`MinUI.zip`** zipped.

The card should now look like this:

```
Bios/  Emus/  Overlays/  Roms/  Saves/  Shaders/  Tools/  h700/  trimui/
MinUI.zip  README.txt  and three files ending in .pakz
```

`h700` is for other devices and does no harm.

> Encore was tried on NextUI 6.14.0 and 6.15.0. A newer one may work too.

## 3. Add Encore

1. Download the zip from [Encore's releases](https://github.com/NVNTKNN/encore/releases/latest) and unpack it.
2. Open `Tools`, then `tg5040`, on the card.
3. Copy **`Encore.pak`** and **`Encore at Power-On.pak`** in there. Copy the two folders in; do not replace `Tools` or `tg5040`.

```
Tools/tg5040/Encore.pak/
Tools/tg5040/Encore at Power-On.pak/
```

## 4. Add games

Put each game in the folder of its system, inside `Roms`:

| System | Folder in `Roms` |
|---|---|
| Game Boy | `Game Boy (GB)` |
| Game Boy Color | `Game Boy Color (GBC)` |
| Game Boy Advance | `Game Boy Advance (GBA)` |
| NES | `Nintendo Entertainment System (FC)` |
| Super Nintendo | `Super Nintendo Entertainment System (SFC)` |
| Genesis / Mega Drive | `Sega Genesis (MD)` |
| PlayStation | `Sony PlayStation (PS)` |

There are more folders for other systems. **Keep the letters in brackets**: they choose the emulator.

- **PlayStation:** `.chd` files are easiest. A game made of `.cue` and `.bin` files goes in its own folder with the same name as the `.cue`.
- **BIOS files:** some systems need one, or work much better with one. PlayStation takes `Bios/PS/psxonpsp660.bin`. The names must match exactly: see [NextUI's list](https://nextui.loveretro.games/getting-started/bios/).
- **Covers:** a PNG with the same name as the game, in a folder called `.media` beside it. For `Roms/Game Boy (GB)/Tetris.zip` that is `Roms/Game Boy (GB)/.media/Tetris.png`. Games without a cover work too. To see `.media` on a Mac, press **Cmd + Shift + .** in Finder.

## 5. Add music

Make a folder called `Music` on the card, then one folder per artist and one per album:

```
Music/Artist/Album (1999)/01 - Song.flac
Music/Artist/Album (1999)/cover.jpg
```

- FLAC and MP3 play.
- The cover can be `cover.jpg`, `cover.png` or `cover.bmp`.
- Songs that are not inside both folders are not found.

**Podcasts** need no files. When Encore is running and the Brick is on Wi-Fi: side switch to music, **Y** for podcasts, **L2**, and scan the code with your phone.

## 6. First start

1. Eject the card properly, put it in the Brick and turn it on.
2. NextUI installs itself. **Do not turn it off.** If the Brick switches off at the end, turn it on again.
3. You are in the NextUI menu. Open **Tools > Settings > FN switch** and set **Volume when toggled** to **Unchanged**.

   Do not skip this. The side switch is NextUI's mute switch, and Encore uses it for music, so without this the music is silent.
4. For Wi-Fi and Bluetooth, look in the same Settings.
5. Open **Tools > Encore**.

## 7. Open Encore at power-on

Open **Tools > Encore at Power-On** once. It says "Encore now opens at power-on". From then on, it does. Open it again to go back to the NextUI menu.

From inside Encore, NextUI is always there: press the **TrimUI** button, then choose **NextUI**.

## The buttons

| | Games | Music (side switch) |
|---|---|---|
| **A** | play | choose, play or pause |
| **B** | back | back |
| **Left / Right** | another game | albums; on the tape deck, 5 seconds back or on |
| **L2 / R2** | genre or system | shuffle / loop: all, this song, off; in podcasts, L2 adds shows |
| **L1 / R1** | jump, in the covers | previous / next album |
| **Up / Down** | another shelf, or another year | previous / next song; in a list, move |
| **Start** | the shelves, and back | play or pause |
| **Select** | a suggestion, the shelves, the years | the tape deck |
| **X** | | shuffle everything; in podcasts, look for new episodes |
| **Y** | the years | from albums to podcasts and back |
| **TrimUI** | menu | menu |

## Updating later

**NextUI:** download the file that ends in `-base.zip`, unpack it, and copy only `MinUI.zip` to the card, still zipped. Turn the Brick on and wait: it takes about two minutes. Games, saves and Encore stay. Copy your `Saves` and `.userdata` folders to a computer first, to be safe.

**Encore:** copy the two folders into `Tools/tg5040` again and replace the old ones. If Encore opens at power-on, get version 1.0.2 or newer before you update NextUI.

## If something is wrong

| What you see | What to do |
|---|---|
| The TrimUI system starts, not NextUI | Check that the card is MBR and not GPT, that `trimui` and `MinUI.zip` are on the card itself and not in a folder, and that `MinUI.zip` is still zipped. [More from NextUI](https://nextui.loveretro.games/support/troubleshooting/) |
| Encore is not in Tools | The two folders must be directly in `Tools/tg5040` |
| Encore closes straight away | There are no games it can start. Check step 4 and the letters in brackets |
| No sound in music | Step 6, part 3 |
| "No music on the card yet" | Step 5: artist folder, then album folder |
| "Installing..." stays on the screen after a NextUI update | Get Encore 1.0.2 or newer. Until then, restart once more |
| The buttons do nothing with USB-C earphones in | Get Encore 1.0.1 or newer |
| Sound comes from the Brick, or games are silent, with USB-C earphones in at power-on | Get Encore 1.0.3 or newer. Until then, take them out and restart, then plug them in |
| Podcasts do not download | Wi-Fi: TrimUI button, **Settings**, **Wi-Fi**. A date that is far off also stops it; it corrects itself on Wi-Fi |
| Anything else | [Open an issue](https://github.com/NVNTKNN/encore/issues) and add the file `.userdata/tg5040/logs/pick.txt` from the card |

## Where these steps come from

Steps 1, 2 and 4 follow [TrimUI's firmware guide](https://github.com/trimui/firmware_brick/releases) and [NextUI's own documentation](https://nextui.loveretro.games/getting-started/installation/). If theirs and this page ever differ, trust theirs. Encore is developed on one Brick, with firmware 1.1.1 and NextUI 6.15.0. This page has not been followed from start to finish on a new one yet, so please open an issue if a step is unclear.
