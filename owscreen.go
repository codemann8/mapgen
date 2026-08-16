package main

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"unsafe"

	"github.com/alttpo/snes/mapping/lorom"
	"golang.org/x/image/math/fixed"
)

// OWWorld identifies which overworld variant to render.
type OWWorld int

const (
	OWWorldLW  OWWorld = iota // Light World  ($00-$3F), $7EF3C5=$02
	OWWorldDW                 // Dark World   ($40-$7F), $7EF3C5=$02
	OWWorldSW                 // Special World($80-$81), $7EF3C5=$02
	OWWorldLW2                // Light World alt ($00-$3F), $7EF3C5=$03 (post-Agahnim)
)

func (w OWWorld) String() string {
	switch w {
	case OWWorldLW:
		return "LW"
	case OWWorldDW:
		return "DW"
	case OWWorldSW:
		return "SW"
	case OWWorldLW2:
		return "LW2"
	}
	return "??"
}

func owScreenPNGName(s *OWScreen) string {
	if s.World == OWWorldLW2 {
		return fmt.Sprintf("%02X-lw2.png", s.ScreenID)
	}
	return fmt.Sprintf("%02X.png", s.ScreenID)
}

func writeOWOverlayImages() bool {
	return drawBGLayerPNGs
}

func overlayPNGName(name string) string {
	n := len(name)
	if n >= 4 && name[n-4:] == ".png" {
		return name[:n-4] + "-overlay.png"
	}
	return name + "-overlay.png"
}

func exportOWScreenImages(s *OWScreen) error {
	if s.Rendered == nil {
		return nil
	}
	if s.World == OWWorldSW && s.ScreenID == 0x80 {
		if err := exportPNG("80-pedestal.png", s.Rendered.SubImage(image.Rect(0, 0, 256, 512))); err != nil {
			return err
		}
		fmt.Println("wrote 80-pedestal.png")
		if err := exportPNG("80-bridge.png", s.Rendered.SubImage(image.Rect(256, 0, 512, 256))); err != nil {
			return err
		}
		fmt.Println("wrote 80-bridge.png")
		if s.PedestalLW2 != nil {
			if err := exportPNG("80-pedestal-lw2.png", s.PedestalLW2.SubImage(image.Rect(0, 0, 256, 512))); err != nil {
				return err
			}
			fmt.Println("wrote 80-pedestal-lw2.png")
		}
		if writeOWOverlayImages() && s.OverlayRendered != nil {
			if err := exportPNG("80-pedestal-overlay.png", s.OverlayRendered.SubImage(image.Rect(0, 0, 256, 512))); err != nil {
				return err
			}
			fmt.Println("wrote 80-pedestal-overlay.png")
			if err := exportPNG("80-bridge-overlay.png", s.OverlayRendered.SubImage(image.Rect(256, 0, 512, 256))); err != nil {
				return err
			}
			fmt.Println("wrote 80-bridge-overlay.png")
		}
		if writeOWOverlayImages() && s.PedestalLW2Ov != nil {
			if err := exportPNG("80-pedestal-lw2-overlay.png", s.PedestalLW2Ov.SubImage(image.Rect(0, 0, 256, 512))); err != nil {
				return err
			}
			fmt.Println("wrote 80-pedestal-lw2-overlay.png")
		}
		return nil
	}
	name := owScreenPNGName(s)
	if err := exportPNG(name, s.Rendered); err != nil {
		return err
	}
	fmt.Printf("wrote %s\n", name)
	if writeOWOverlayImages() && s.OverlayRendered != nil {
		oname := overlayPNGName(name)
		if err := exportPNG(oname, s.OverlayRendered); err != nil {
			return err
		}
		fmt.Printf("wrote %s\n", oname)
	}
	return nil
}

// OWScreen holds the state and rendered output for a single overworld screen.
type OWScreen struct {
	ScreenID uint8
	World    OWWorld

	// Parent is the NW screen of a large 2x2 area; equal to ScreenID when small.
	Parent uint8
	QCol   int
	QRow   int
	Large  bool

	WRAM WRAMArray
	VRAM VRAMArray
	OAM  OAMArray

	Rendered        *image.NRGBA
	OverlayRendered *image.NRGBA
	PedestalLW2     *image.NRGBA
	PedestalLW2Ov   *image.NRGBA

	e System
}

// GridPos returns the column and row within the world's atlas grid for this screen.
func (s *OWScreen) GridPos() (col, row int) {
	switch s.World {
	case OWWorldSW:
		col = int(s.ScreenID & 0x01)
		row = 0
	default:
		col = int(s.ScreenID & 0x07)
		row = int((s.ScreenID >> 3) & 0x07)
	}
	return
}

// JP 1.0 tables in bank $02.
const (
	owScreenSizeAddr uint32 = 0x02_F5F1
	owTransPosYAddr  uint32 = 0x02_A7BB
	owTransPosXAddr  uint32 = 0x02_A83B
)

func owIsLargeAreaChild(rom []byte, id uint8) bool {
	if !owIsLargeScreen(rom, id) {
		return false
	}
	parent, _, _ := owParentAndQuadrant(rom, id)
	return parent != id
}

func owIsLargeScreen(rom []byte, id uint8) bool {
	if id == 0x81 {
		return true
	}
	if id >= 0x80 {
		return false
	}
	addr, err := lorom.BusAddressToPak(owScreenSizeAddr + uint32(id))
	if err != nil || int(addr) >= len(rom) {
		return false
	}
	return rom[addr] == 0
}

func owReadTransPos(rom []byte, table uint32, screen uint8) uint16 {
	addr, err := lorom.BusAddressToPak(table + uint32(screen&0x3F)*2)
	if err != nil || int(addr)+1 >= len(rom) {
		return 0
	}
	return read16(rom, addr)
}

// owParentAndQuadrant returns the NW screen of a large area and the
// 32-tile map16 origin of this screen within that 64x64 buffer.
// Large-area members share the same OverworldTransitionPosition origin.
func owParentAndQuadrant(rom []byte, screen uint8) (parent uint8, qCol, qRow int) {
	if screen == 0x81 {
		return 0x81, 0, 0
	}
	if screen >= 0x80 || !owIsLargeScreen(rom, screen) {
		return screen, 0, 0
	}

	posX := owReadTransPos(rom, owTransPosXAddr, screen)
	posY := owReadTransPos(rom, owTransPosYAddr, screen)
	parentCol := int(posX >> 9)
	parentRow := int(posY >> 9)
	col := int(screen & 7)
	row := int((screen >> 3) & 7)
	parent = uint8(parentRow<<3|parentCol) | (screen & 0x40)
	qCol = (col - parentCol) * 32
	qRow = (row - parentRow) * 32
	if qCol < 0 || qCol > 32 || qRow < 0 || qRow > 32 {
		return screen, 0, 0
	}
	return parent, qCol, qRow
}

// processOWScreen loads one overworld screen via the game's own decode
// routines and renders it from the map16 buffer.
func processOWScreen(screen *OWScreen, initEmu *System) {
	var err error

	e := &screen.e
	e.WRAM = &screen.WRAM
	e.VRAM = &screen.VRAM
	e.OAM = &screen.OAM
	if err = e.InitEmulatorFrom(initEmu); err != nil {
		panic(err)
	}

	wram := e.WRAM[:]

	switch screen.World {
	case OWWorldLW2:
		wram[0xF3C5] = 0x03
		wram[0xF3CA] = 0x00
		// Pedestal pulled: woods overlay $9E instead of $9D.
		wram[0xF300] |= 0x40
	case OWWorldDW:
		wram[0xF3C5] = 0x02
		wram[0xF3CA] = 0x40
	default:
		wram[0xF3C5] = 0x02
		wram[0xF3CA] = 0x00
	}
	// Mushroom (sprite $E7) despawns in prep if $7EF344 >= 2 (powder).
	wram[0xF344] = 0
	// Link's house exit (room $0104 set $15). Set 0 keeps these.
	// Only sprite-aux; $0AB5 is BG2 and must stay unset for SW.
	wram[0x0AAD] = 0x03
	wram[0x0AAE] = 0x01

	parent, qCol, qRow := owParentAndQuadrant(e.ROM, screen.ScreenID)
	screen.Parent = parent
	screen.QCol = qCol
	screen.QRow = qRow
	screen.Large = owIsLargeScreen(e.ROM, screen.ScreenID)
	e.HWIO.Dyn[setOWScreenPC&0xffff-0x5000] = parent
	// ReloadSubscreenOverlay indexes special-world overlays by $A0, not $8A.
	switch screen.ScreenID {
	case 0x80:
		write16(wram, 0xA0, 0x0180)
	case 0x81:
		write16(wram, 0xA0, 0x0182)
	}

	fmt.Printf("OW %s screen %02X: load parent %02X quadrant (%d,%d) large=%v\n",
		screen.World, screen.ScreenID, parent, qCol, qRow, screen.Large)

	if err = e.ExecAt(loadOWScreenPC, donePC); err != nil {
		fmt.Fprintf(os.Stderr, "OW %s screen %02X: %v\n", screen.World, screen.ScreenID, err)
		return
	}

	e.CPU.OnPC = nil
	fmt.Printf("OW %s screen %02X: rendering\n", screen.World, screen.ScreenID)
	renderOWScreen(screen)
}

// renderOWScreen composites the map16 buffer at $7E2000 with the tileset in
// VRAM and palettes in $7EC300. Small screens are 512x512; large 2x2 areas
// are the full 1024x1024 (all four quadrants).
func renderOWScreen(screen *OWScreen) {
	e := &screen.e
	wram := e.WRAM[:]

	cgram := (*(*[0x100]uint16)(unsafe.Pointer(&wram[0xC300])))[:]
	pal := cgramToPalette(cgram)

	map16 := (*(*[0x1000]uint16)(unsafe.Pointer(&wram[0x2000])))[:]
	tileset := e.VRAM[0x4000:0x10000]

	map16Rom, err := lorom.BusAddressToPak(0x0F_8000)
	if err != nil {
		fmt.Fprintf(os.Stderr, "OW %s screen %02X: map16 rom addr: %v\n", screen.World, screen.ScreenID, err)
		return
	}

	tiles := 32
	if screen.Large {
		tiles = 64
	}
	px := tiles * 16

	bg1p := [2]*image.Paletted{
		image.NewPaletted(image.Rect(0, 0, px, px), pal),
		image.NewPaletted(image.Rect(0, 0, px, px), pal),
	}
	bg2p := [2]*image.Paletted{
		image.NewPaletted(image.Rect(0, 0, px, px), pal),
		image.NewPaletted(image.Rect(0, 0, px, px), pal),
	}

	rom := e.ROM
	drawOWMap16(bg2p, map16, rom, map16Rom, tileset, tiles, tiles)

	// Tiles first. $20 overlays (Death Mountain clouds, pyramid) sit in
	// transparent holes behind the map. Fog/shadow ($72) go on after sprites.
	g := image.NewNRGBA(image.Rect(0, 0, px, px))
	ComposeToNonPaletted(g, pal, bg1p, bg2p, false, false)

	hasOverlay := drawOWOverlays && (wram[0x1D]&0x01 != 0 || (screen.World == OWWorldSW && screen.ScreenID == 0x80))
	if hasOverlay {
		applyOWOverlays(screen, g, pal, bg1p, bg2p, rom, map16Rom, tileset, tiles, false)
	}

	drawOWSprites(screen, g)

	var preOverlay *image.NRGBA
	if screen.World == OWWorldSW && screen.ScreenID == 0x80 {
		preOverlay = cloneNRGBA(g)
	}

	if hasOverlay {
		applyOWOverlays(screen, g, pal, bg1p, bg2p, rom, map16Rom, tileset, tiles, true)
	}

	if drawNumbers {
		id := screen.ScreenID
		if screen.Large {
			id = screen.Parent
		}
		drawShadowedStringSmall(
			g,
			image.NewUniform(color.RGBA{255, 255, 255, 255}),
			fixed.Point26_6{X: fixed.I(4), Y: fixed.I(4 + 13)},
			fmt.Sprintf("%02X", id),
		)
	}

	if screen.World == OWWorldSW && screen.ScreenID == 0x80 {
		// Unused bottom-right quadrant of the Master Sword grove.
		clearNRGBARect(g, 256, 256, 256, 256)
	}

	screen.Rendered = g
	if writeOWOverlayImages() {
		screen.OverlayRendered = renderOWOverlayImage(screen, pal, bg1p, bg2p, rom, map16Rom, tileset, tiles, px)
	}
	if preOverlay != nil && (drawOWOverlays || writeOWOverlayImages()) {
		renderOWPedestalLW2(screen, preOverlay, rom, map16Rom, tiles, px)
	}
}

func cloneNRGBA(src *image.NRGBA) *image.NRGBA {
	d := image.NewNRGBA(src.Bounds())
	copy(d.Pix, src.Pix)
	return d
}

func loadPostPedestalWoodsOverlay(from *System) (ovMap []uint16, tileset []uint8, pal color.Palette, err error) {
	var wram WRAMArray
	var vram VRAMArray
	var oam OAMArray
	e := System{WRAM: &wram, VRAM: &vram, OAM: &oam}
	if err = e.InitEmulatorFrom(from); err != nil {
		return
	}
	wram[0xF3C5] = 0x03
	wram[0xF3CA] = 0
	wram[0xF300] |= 0x40
	write16(wram[:], 0xA0, 0)
	e.HWIO.Dyn[setOWScreenPC&0xffff-0x5000] = 0
	if err = e.ExecAt(loadOWScreenPC, donePC); err != nil {
		return
	}
	ovMap = copyOWOverlayMap(wram[:])
	tileset = append([]uint8(nil), e.VRAM[0x4000:0x10000]...)
	cgram := (*(*[0x100]uint16)(unsafe.Pointer(&wram[0xC300])))[:]
	pal = cgramToPalette(cgram)
	return
}

func renderOWPedestalLW2(screen *OWScreen, base *image.NRGBA, rom []byte, map16Rom uint32, tiles, px int) {
	ovMap, woodsTiles, woodsPal, err := loadPostPedestalWoodsOverlay(&screen.e)
	if err != nil {
		fmt.Fprintf(os.Stderr, "OW SW screen 80: lw2 pedestal overlay: %v\n", err)
		return
	}
	ovLayers := [2]*image.Paletted{
		image.NewPaletted(image.Rect(0, 0, px, px), woodsPal),
		image.NewPaletted(image.Rect(0, 0, px, px), woodsPal),
	}
	drawOWMap16(ovLayers, ovMap, rom, map16Rom, woodsTiles, tiles, 32)
	clip := image.Rect(0, 0, 256, px)
	if drawOWOverlays {
		g := cloneNRGBA(base)
		blitOWOverlay(g, woodsPal, ovLayers, true, clip, 0, 0, false, ovLayers, 255)
		if drawNumbers {
			drawShadowedStringSmall(
				g,
				image.NewUniform(color.RGBA{255, 255, 255, 255}),
				fixed.Point26_6{X: fixed.I(4), Y: fixed.I(4 + 13)},
				"80",
			)
		}
		clearNRGBARect(g, 256, 256, 256, 256)
		screen.PedestalLW2 = g
	}
	if writeOWOverlayImages() {
		ov := image.NewNRGBA(image.Rect(0, 0, px, px))
		blitOWOverlay(ov, woodsPal, ovLayers, false, clip, 0, 0, false, ovLayers, 128)
		screen.PedestalLW2Ov = ov
	}
	fmt.Printf("OW SW screen 80: overlay $9E (pedestal lw2, woods gfx)\n")
}

func clearNRGBARect(g *image.NRGBA, x, y, w, h int) {
	for yy := y; yy < y+h; yy++ {
		for xx := x; xx < x+w; xx++ {
			g.SetNRGBA(xx, yy, color.NRGBA{})
		}
	}
}

func drawOWMap8(layers [2]*image.Paletted, z uint16, tiles []uint8, tx, ty int) {
	p := (z & 0x2000) >> 13
	draw4bppBGTile(layers[p], z, tiles, tx, ty)
}

func renderOWOverlayImage(screen *OWScreen, pal color.Palette, ovLayers, mapLayers [2]*image.Paletted, rom []byte, map16Rom uint32, tileset []uint8, tiles, px int) *image.NRGBA {
	wram := screen.e.WRAM[:]
	g := image.NewNRGBA(image.Rect(0, 0, px, px))
	if screen.World == OWWorldSW && screen.ScreenID == 0x80 {
		drawOWMap16(ovLayers, copyOWOverlayMap(wram), rom, map16Rom, tileset, tiles, 32)
		blitOWOverlay(g, pal, ovLayers, false, image.Rect(0, 0, 256, px), 0, 0, false, mapLayers, 128)
		blitOWOverlay(g, pal, mapLayers, false, image.Rect(256, 0, 512, 256), 0, 256, false, mapLayers, 128)
		clearNRGBARect(g, 256, 256, 256, 256)
		return g
	}
	if wram[0x1D]&0x01 == 0 {
		return nil
	}
	drawOWMap16(ovLayers, copyOWOverlayMap(wram), rom, map16Rom, tileset, tiles, 32)
	blitOWOverlay(g, pal, ovLayers, false, g.Bounds(), 0, 0, false, mapLayers, 128)
	return g
}

func copyOWOverlayMap(wram []byte) []uint16 {
	src := (*(*[0x800]uint16)(unsafe.Pointer(&wram[0x4000])))[:]
	out := make([]uint16, len(src))
	copy(out, src)
	return out
}

func applyOWOverlays(screen *OWScreen, g *image.NRGBA, pal color.Palette, ovLayers, mapLayers [2]*image.Paletted, rom []byte, map16Rom uint32, tileset []uint8, tiles int, front bool) {
	wram := screen.e.WRAM[:]
	half := wram[0x9A]&0x40 != 0
	fogID := wram[0x8C]

	if screen.World == OWWorldSW && screen.ScreenID == 0x80 {
		if !front {
			return
		}
		// sw.png / 80-pedestal always use grove fog $97. Do not require $1D;
		// $7E4000 is that overlay after the $80 load.
		drawOWMap16(ovLayers, copyOWOverlayMap(wram), rom, map16Rom, tileset, tiles, 32)
		blitOWOverlay(g, pal, ovLayers, true, image.Rect(0, 0, 256, g.Bounds().Dy()), 0, 0, false, mapLayers, 255)
		fmt.Printf("OW %s screen %02X: overlay $8C=%02X (grove fog)\n",
			screen.World, screen.ScreenID, fogID)
		// Overlay $94 is the $80 map. $E7 bit 0 scrolls BG1 down 256 so the
		// unused bottom-right quadrant sits over the bridge as the shadow.
		blitOWOverlay(g, pal, mapLayers, true, image.Rect(256, 0, 512, 256), 0, 256, false, mapLayers, 255)
		fmt.Printf("OW %s screen %02X: overlay $94 bridge shadow\n",
			screen.World, screen.ScreenID)
		return
	}

	if wram[0x1D]&0x01 == 0 || front != half {
		return
	}
	drawOWMap16(ovLayers, copyOWOverlayMap(wram), rom, map16Rom, tileset, tiles, 32)
	// $20 (clouds, pyramid): only backdrop is in color math, so the overlay
	// shows through transparent map pixels. $72 fog is a half-add on top.
	blitOWOverlay(g, pal, ovLayers, half, g.Bounds(), 0, 0, !front, mapLayers, 255)
	fmt.Printf("OW %s screen %02X: overlay $8C=%02X $9A=%02X\n",
		screen.World, screen.ScreenID, fogID, wram[0x9A])
}

// blitOWOverlay draws overlay pixels. srcDX/srcDY sample at (x+srcDX, y+srcDY).
// If behind, skip pixels where the main map is opaque.
func blitOWOverlay(g *image.NRGBA, pal color.Palette, ov [2]*image.Paletted, half bool, clip image.Rectangle, srcDX, srcDY int, behind bool, mapLayers [2]*image.Paletted, outA uint8) {
	clip = clip.Intersect(g.Bounds())
	ob := ov[0].Bounds()
	n := len(pal)
	if outA == 0 {
		outA = 255
	}
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			if behind && pick(mapLayers[0].ColorIndexAt(x, y), mapLayers[1].ColorIndexAt(x, y)) != 0 {
				continue
			}
			sx, sy := x+srcDX, y+srcDY
			if !image.Pt(sx, sy).In(ob) {
				continue
			}
			c := pick(ov[0].ColorIndexAt(sx, sy), ov[1].ColorIndexAt(sx, sy))
			if c == 0 || int(c) >= n {
				continue
			}
			or, og, obc, _ := pal[c].RGBA()
			if half {
				dr, dg, db, da := g.At(x, y).RGBA()
				if da == 0 {
					g.SetNRGBA(x, y, color.NRGBA{
						R: uint8(or >> 8),
						G: uint8(og >> 8),
						B: uint8(obc >> 8),
						A: outA,
					})
					continue
				}
				g.SetNRGBA(x, y, color.NRGBA{
					R: uint8((dr>>1 + or>>1) >> 8),
					G: uint8((dg>>1 + og>>1) >> 8),
					B: uint8((db>>1 + obc>>1) >> 8),
					A: 255,
				})
				continue
			}
			g.SetNRGBA(x, y, color.NRGBA{
				R: uint8(or >> 8),
				G: uint8(og >> 8),
				B: uint8(obc >> 8),
				A: outA,
			})
		}
	}
}

// drawOWMap16 writes srcTiles×srcTiles map16 (64-wide buffer) into destTiles×destTiles,
// wrapping the source so a 32×32 overlay covers a large 64×64 area.
func drawOWMap16(layers [2]*image.Paletted, map16 []uint16, rom []byte, map16Rom uint32, tileset []uint8, destTiles, srcTiles int) {
	if srcTiles <= 0 {
		return
	}
	for row := 0; row < destTiles; row++ {
		for col := 0; col < destTiles; col++ {
			sr := row % srcTiles
			sc := col % srcTiles
			idx := sr*64 + sc
			if idx < 0 || idx >= len(map16) {
				continue
			}
			id := map16[idx]
			def := map16Rom + uint32(id)*8
			if int(def)+8 > len(rom) {
				continue
			}
			tl := read16(rom, def)
			tr := read16(rom, def+2)
			bl := read16(rom, def+4)
			br := read16(rom, def+6)
			tx := col * 2
			ty := row * 2
			drawOWMap8(layers, tl, tileset, tx, ty)
			drawOWMap8(layers, tr, tileset, tx+1, ty)
			drawOWMap8(layers, bl, tileset, tx, ty+1)
			drawOWMap8(layers, br, tileset, tx+1, ty+1)
		}
	}
}

// JP 1.0 Overworld_SpritePointers in bank $09.
// state_1 = Zelda rescued ($7EF3C5=02), state_2 = Agahnim dead ($7EF3C5=03).
const (
	owSpritePtrState1  uint32 = 0x09_C901
	owSpritePtrState2  uint32 = 0x09_CA21
	owSpritePrepFrames        = 1
	owSpriteDrawFrames        = 1
)

type owSprite struct {
	id    uint8
	index int
	x     uint16
	y     uint16
}

func owSpritePointerTable(world OWWorld) uint32 {
	if world == OWWorldLW2 {
		return owSpritePtrState2
	}
	return owSpritePtrState1
}

// parseOWSprites reads the area's overworld sprite list. Coords are world
// pixels, relative to the top-left of $040A (the parent for a large 2x2).
func parseOWSprites(rom []byte, area uint8, world OWWorld) []owSprite {
	table := owSpritePointerTable(world)
	ptrPak, err := lorom.BusAddressToPak(table + uint32(area)*2)
	if err != nil || int(ptrPak)+1 >= len(rom) {
		return nil
	}
	ptr := read16(rom, ptrPak)
	listPak, err := lorom.BusAddressToPak(0x09_0000 | uint32(ptr))
	if err != nil {
		return nil
	}

	areaX := uint16(area&7) * 0x200
	areaY := uint16((area>>3)&7) * 0x200

	var out []owSprite
	idx := 0
	for off := listPak; int(off)+2 < len(rom); off += 3 {
		y := read8(rom, off)
		if y == 0xFF {
			break
		}
		x := read8(rom, off+1)
		id := read8(rom, off+2)
		if id < 0xF3 {
			out = append(out, owSprite{
				id:    id,
				index: idx,
				x:     areaX + uint16(x)<<4,
				y:     areaY + uint16(y)<<4,
			})
		}
		idx++
	}
	return out
}

func spawnOWSprite(wram []byte, spr owSprite, slot uint8) {
	for i := uint32(0); i < 16; i++ {
		write8(wram, 0x0DD0+i, 0)
	}
	// Ancillae and garnishes emit leftover 8x8 OAM if they survive the clone.
	for i := uint32(0); i < 10; i++ {
		write8(wram, 0x0C4A+i, 0)
	}
	for i := uint32(0); i < 30; i++ {
		write8(wram, 0x1F800+i, 0)
	}
	write8(wram, 0x0E20+uint32(slot), spr.id)
	write8(wram, 0x0DD0+uint32(slot), 0x08)
	write8(wram, 0x0D10+uint32(slot), uint8(spr.x))
	write8(wram, 0x0D30+uint32(slot), uint8(spr.x>>8))
	write8(wram, 0x0D00+uint32(slot), uint8(spr.y))
	write8(wram, 0x0D20+uint32(slot), uint8(spr.y>>8))
	write8(wram, 0x0F20+uint32(slot), 0)
	write8(wram, 0x0E30+uint32(slot), 0)
	write8(wram, 0x0CBA+uint32(slot), 0)
	write8(wram, 0x0D50+uint32(slot), 0)
	write8(wram, 0x0D40+uint32(slot), 0)
	write8(wram, 0x0F70+uint32(slot), 0)
	write8(wram, 0x0F80+uint32(slot), 0)
	write8(wram, 0x0D80+uint32(slot), 0)
	write8(wram, 0x0DA0+uint32(slot), 0)
	write8(wram, 0x0DC0+uint32(slot), 0)
	write8(wram, 0x0DE0+uint32(slot), 0)
	write8(wram, 0x0E80+uint32(slot), 0)
	write8(wram, 0x0E90+uint32(slot), 0)
	write8(wram, 0x0EB0+uint32(slot), 0)
	write8(wram, 0x0EC0+uint32(slot), 0)
}

func centerOWCamera(wram []byte, x, y uint16) (bgX, bgY uint16) {
	if x > 0x80 {
		bgX = x - 0x80
	}
	if y > 0x80 {
		bgY = y - 0x80
	}
	write16(wram, 0xE0, bgX)
	write16(wram, 0xE2, bgX)
	write16(wram, 0xE6, bgY)
	write16(wram, 0xE8, bgY)
	write16(wram, 0x22, x)
	write16(wram, 0x20, y)
	write8(wram, 0x4B, 0x0C)
	write8(wram, 0x037B, 0x01)
	write8(wram, 0x5D, 0x00)
	return
}

func spriteWorldXY(wram []byte, slot uint8) (x, y uint16) {
	yl := read8(wram, 0x0D00+uint32(slot))
	yh := read8(wram, 0x0D20+uint32(slot))
	xl := read8(wram, 0x0D10+uint32(slot))
	xh := read8(wram, 0x0D30+uint32(slot))
	y = uint16(yl) | uint16(yh)<<8
	x = uint16(xl) | uint16(xh)<<8
	return
}

func clearOWOAM(wram []byte) {
	for i := 0; i < 128; i++ {
		wram[0x0800+i*4+0] = 0
		wram[0x0800+i*4+1] = 0xF0
		wram[0x0800+i*4+2] = 0
		wram[0x0800+i*4+3] = 0
		wram[0x0A20+i] = 0
	}
}

// owSpriteExtraFrames is extra HandleAllSprites calls after prep.
// Most OW sprites draw on the first active frame. Zora stay hidden
// until a long timer elapses, so they get a forced surface state.
func owSpriteExtraFrames(id uint8) int {
	switch id {
	case 0x55, 0x56: // swimming / walking Zora
		return 2
	case 0x4c: // Geldman
		return 8
	case 0x41, 0x42, 0x43, 0x45: // Blue Guard / Green Guard
		return 6
	case 0x17: // Hoarder
		return 4
	case 0xB9: // Bully / Pink Ball
		return 2
	default:
		return owSpriteDrawFrames
	}
}

func forceOWSpriteVisible(wram []byte, id uint8) {
	switch id {
	case 0x55:
		// Attack pose ($0D80=2, $0DC0=5) is the surfaced head. A long
		// surface timer walks into fireball spawn (8x8 garnish tiles).
		write8(wram, 0x0D80, 2)
		write8(wram, 0x0DF0, 0x50)
		write8(wram, 0x0DC0, 5)
		write8(wram, 0x0E90, 0)
		write8(wram, 0x0E60, read8(wram, 0x0E60)|0x40)
	case 0x56:
		// Walking AI ($0DA0=2). Wait draws nothing; surface is splash 8x8s.
		write8(wram, 0x0DA0, 2)
		write8(wram, 0x0D80, 0)
		write8(wram, 0x0DE0, 0)
		write8(wram, 0x0EB0, 0)
		write8(wram, 0x0DC0, 0)
		write8(wram, 0x0EC0, 0)
		write8(wram, 0x0F70, 0)
		write8(wram, 0x0F80, 0)
	case 0xE7:
		// Draw puts Link on the sprite; mushroom then GrantItemReceipts.
		// $037B does not apply — it uses CheckDamageToLink_same_layer.
		write8(wram, 0x4D, 1)
		write8(wram, 0x0DC0, 0)
		write8(wram, 0xF344, 0)
	case 0x1A:
		// DW smithy is the frog when $0E80=2. Prep only sets that if $7EF3CA has bit 6.
		if read8(wram, 0xF3CA)&0x40 != 0 {
			write8(wram, 0x0E80, 2)
			write8(wram, 0x0D80, 0)
			write8(wram, 0x0F70, 0)
			write8(wram, 0x0F80, 0x10)
		}
	case 0xB9:
		// Prep leaves the ball in slot 0 and SpawnBully in another slot, on
		// top of each other. Next frame the bully punts the ball off-screen.
		stabilizeBullyPair(wram)
	}
}

func stabilizeBullyPair(wram []byte) {
	var bully int = -1
	for i := 1; i < 16; i++ {
		if read8(wram, 0x0DD0+uint32(i)) != 0 && read8(wram, 0x0E20+uint32(i)) == 0xB9 {
			bully = i
			break
		}
	}
	if bully < 0 {
		return
	}
	bx, by := spriteWorldXY(wram, uint8(bully))
	bx += 0x20
	write8(wram, 0x0D10, uint8(bx))
	write8(wram, 0x0D30, uint8(bx>>8))
	write8(wram, 0x0D00, uint8(by))
	write8(wram, 0x0D20, uint8(by>>8))
	for _, slot := range []uint32{0, uint32(bully)} {
		write8(wram, 0x0D50+slot, 0)
		write8(wram, 0x0D40+slot, 0)
		write8(wram, 0x0F70+slot, 0)
		write8(wram, 0x0F80+slot, 0)
		write8(wram, 0x0D80+slot, 0)
		write8(wram, 0x0E90+slot, 0)
	}
}

// drawOWSprites activates each overworld sprite in isolation, advances the
// same number of frames used for underworld stills, then composites OAM.
func drawOWSprites(screen *OWScreen, g *image.NRGBA) {
	area := screen.Parent
	if !screen.Large {
		area = screen.ScreenID
	}
	sprites := parseOWSprites(screen.e.ROM, area, screen.World)
	if len(sprites) == 0 {
		return
	}
	fmt.Printf("OW %s screen %02X: %d sprites\n", screen.World, screen.ScreenID, len(sprites))

	areaX := int(area&7) * 0x200
	areaY := int((area>>3)&7) * 0x200
	handleAll := fastRomBank | 0x06_8328
	handleDone := fastRomBank | 0x06_83C1

	yellow := image.NewUniform(color.RGBA{255, 255, 0, 200})
	red := image.NewUniform(color.RGBA{255, 48, 48, 200})

	for _, spr := range sprites {
		e := System{}
		if err := e.InitEmulatorFrom(&screen.e); err != nil {
			fmt.Fprintf(os.Stderr, "OW %s screen %02X sprite %02X: clone: %v\n",
				screen.World, screen.ScreenID, spr.id, err)
			continue
		}
		e.CPU.OnPC = nil
		e.CPU.RDBR = 0x06
		wram := e.WRAM[:]

		spawnOWSprite(wram, spr, 0)
		write8(wram, 0x1B, 0)
		write8(wram, 0x11, 0)

		frames := owSpritePrepFrames + owSpriteExtraFrames(spr.id)
		var bgX, bgY uint16
		for frame := 0; frame < frames; frame++ {
			if frame == owSpritePrepFrames {
				forceOWSpriteVisible(wram, spr.id)
			}
			x, y := spriteWorldXY(wram, 0)
			if read8(wram, 0x0DD0) == 0 {
				x, y = spr.x, spr.y
			}
			bgX, bgY = centerOWCamera(wram, x, y)
			clearOWOAM(wram)
			wram[0x1A]++
			if err := e.ExecAtUntil(handleAll, handleDone, 0x400000); err != nil {
				fmt.Fprintf(os.Stderr, "OW %s screen %02X sprite %02X: frame %d: %v\n",
					screen.World, screen.ScreenID, spr.id, frame, err)
				break
			}
		}

		renderOAMSpritesFromWRAM(g, &e, int(bgX), int(bgY), areaX, areaY)

		if !drawSpriteHitboxes && !drawSpriteLabels {
			continue
		}
		st := read8(wram, 0x0DD0)
		x, y := spriteWorldXY(wram, 0)
		lx := int(x) - areaX
		ly := int(y) - areaY
		clr := image.Image(yellow)
		if st == 0 {
			clr = red
		}
		if drawSpriteHitboxes {
			hb := hitbox[read8(wram, 0x0F60)&0x1F]
			drawOutlineBox(g, clr, lx+hb.X, ly+hb.Y, hb.W, hb.H)
		}
		if drawSpriteLabels {
			drawShadowedStringSmall(
				g, clr,
				fixed.Point26_6{X: fixed.I(lx), Y: fixed.I(ly + 13)},
				fmt.Sprintf("%d", spr.index),
			)
		}
	}
}
