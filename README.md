# mapgen

Renders *The Legend of Zelda: A Link to the Past* dungeon rooms and overworld screens from a ROM by running the game’s own loaders in a small SNES emulator.

## Install

1. Install [Go](https://go.dev/dl/) (1.21 or newer). Use the installer for your system and accept the defaults.
2. Open a terminal in this folder.
3. Build:

```text
go build -o roomloader.exe .
```

On macOS or Linux, drop the `.exe`:

```text
go build -o roomloader .
```

You also need an ALTTP ROM. Put it in this folder. Japanese 1.0 works best. If the file is not named `alttp-jp.sfc`, pass the path as the last argument.

Pictures are written under `data/`, in a folder named after the ROM, for example `data/alttp-jp-data`. That `data/` folder is gitignored.

## Usage

```text
roomloader.exe [options] [rom]
```

If you omit the ROM, it looks for `alttp-jp.sfc`. With no options, it loads every dungeon room and prints which ones have enemy-reachable pits.

### Overworld

| Option | Default | What it does |
| --- | --- | --- |
| `-owmap` | off | Render overworld atlases: `lw.png`, `dw.png`, `sw.png`, and `lw2.png` (post-Agahnim Light World). |
| `-owscreens` | atlases | Write one PNG per screen instead of the atlases. Omit the list or pass `*` for every screen (`$00`–`$81`, including LW2). Or give hex IDs (`2C`, `00,2C,80`, `00..07`). Implies `-owmap`. A ROM path after the flag is not treated as the list. |
| `-overlay` | on | Draw background overlays on the base images (fog, clouds, rain, pyramid, grove mist, bridge shadow). Use `-overlay=false` to skip them. |
| `-bgpngs` | off | Also write overlay-only images on a transparent background at 50% opacity: `<name>-overlay.png` (for example `00-overlay.png`, `lw-overlay.png`). |

**Atlases.** Light and Dark World atlases are 8×8 screens (512×512 each). `sw.png` is special: `$80` on the left (512×512, unused bottom-right is transparent) and `$81` as a 1024×1024 map to the right.

**Individual screens.** Small screens are 512×512. Large 2×2 areas are one 1024×1024 image named for the northwest parent only — the other three quadrant IDs are skipped (you will see `skip (quadrant of XX)`). Post-Agahnim Light World files are named like `2C-lw2.png`.

**Special world `$80` / `$81`.** `$80` writes `80-pedestal.png` (left half, grove fog), `80-bridge.png` (top-right, bridge shadow), and `80-pedestal-lw2.png` (same pedestal with the post-pedestal woods overlay). `$81` (Zora’s Domain) is a 1024×1024 2×2. `sw-overlay.png` includes only the grove fog on the pedestal, not the post-pedestal overlay or the bridge shadow.

**Sprites and labels.** Overworld enemies and NPCs are drawn from each screen’s sprite list. `-labels` prints the 0-based index in that list, not the sprite slot.

### Dungeon rooms

| Option | Default | What it does |
| --- | --- | --- |
| `-rooms` | all (`000`–`127`) | Hex room IDs. Commas and ranges work: `004`, `12,57`, `000..00F`. |
| `-eg1` | off | Stitch Light World / first dungeon block rooms into `eg1.png`. |
| `-eg2` | off | Stitch Dark World / later dungeon rooms into `eg2.png`. |
| `-roompngs` | off | Write one PNG per room. |
| `-bgpngs` | off | Write each room’s four background layers as separate PNGs. With `-owmap`, see Overworld. |
| `-overlay` | off for dungeons | With `-eg1`/`-eg2`, tint reachable tiles. Pass `-overlay` to turn this on. |
| `-entmin` / `-entmax` | `0` / `84` | Hex entrance ID range used when loading rooms. |
| `-static` | off | Use the stock JP 1.0 entrance-to-room table. |
| `-entrancemap` | off | Print the entrance-to-room map to the terminal. |

### Drawing

| Option | Default | What it does |
| --- | --- | --- |
| `-numbers` | on | Draw room or overworld screen IDs on the image. |
| `-bg1p0` `-bg1p1` `-bg2p0` `-bg2p1` | on | Toggle each background priority layer. |
| `-gamma` | off | Apply the bsnes gamma ramp. |
| `-hitboxes` | off | Draw sprite hitboxes. |
| `-labels` | off | Draw sprite labels. Dungeon rooms use the sprite slot. Overworld uses the 0-based index in that screen’s sprite list. |
| `-oopsall` | none | Hex sprite ID; replace every eligible enemy with that sprite. |
| `-excludesprites` | built-in list | Extra hex IDs (comma-separated) to skip when using `-oopsall`. |

### GIFs

| Option | Default | What it does |
| --- | --- | --- |
| `-gifs` | off | Render a GIF per room. |
| `-animate` | off | Animate the room being drawn tile by tile. |
| `-animdelay` | `15` | Delay between those drawing frames. |
| `-movementframes` | `0` | After the room loads, record this many frames of enemy movement. |
| `-optimize` | on | Shrink GIFs with delta frames. |

### Examples

Overworld atlases:

```text
roomloader.exe -owmap alttp.sfc
```

Every overworld screen as its own PNG (no atlases):

```text
roomloader.exe -owscreens alttp.sfc
```

A few screens, plus standalone overlay images:

```text
roomloader.exe -owscreens 2C,00,1B,80 -bgpngs alttp.sfc
```

Atlases without fog or clouds:

```text
roomloader.exe -owmap -overlay=false alttp.sfc
```

Dungeon atlas plus per-room pictures:

```text
roomloader.exe -eg1 -eg2 -roompngs -rooms 000..07F alttp.sfc
```
