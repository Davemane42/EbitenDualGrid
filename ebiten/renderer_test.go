package ebitenrender

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	cpurender "github.com/davemane42/EbitenDualGrid/image"
	"github.com/hajimehoshi/ebiten/v2"
)

func fillRGBA(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func newMaskNRGBA(width, height int, alpha uint8) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: alpha})
		}
	}
	return img
}

type renderPixelGame struct {
	err error
}

func (g *renderPixelGame) Update() error {
	g.err = errors.Join(
		checkMaskAlphaPixels(),
		checkUnnormalizedLayerPixels(),
		checkNormalVariantPixels(),
		checkCellOverlayPixels(),
		checkCellOverlayVariantPixels(),
		checkCellOverlayOverhangPixels(),
		checkAutoCapOverlayPixels(),
		checkChunkSeamPixels(),
		checkTallChunkBorderPixels(),
		checkDownwardChunkBorderPixels(),
		checkLargeOverhangCullingPixels(),
		checkWorldBoundsPixels(),
		checkDebugPixels(),
		checkRendererCacheLifecycle(),
		checkCPURendererParity(),
	)
	return ebiten.Termination
}

func (g *renderPixelGame) Draw(*ebiten.Image) {}

func (g *renderPixelGame) Layout(_, _ int) (int, int) { return 1, 1 }

func TestRenderingPixels(t *testing.T) {
	game := &renderPixelGame{}
	if err := ebiten.RunGame(game); err != nil {
		t.Fatal(err)
	}
	if game.err != nil {
		t.Fatal(game.err)
	}
}

func checkMaskAlphaPixels() error {
	tests := []struct {
		name         string
		textureAlpha uint8
		maskAlpha    uint8
		expected     uint8
	}{
		{name: "opaque texture", textureAlpha: 255, maskAlpha: 128, expected: 128},
		{name: "soft texture", textureAlpha: 128, maskAlpha: 128, expected: 64},
	}
	for _, tt := range tests {
		texture := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		texture.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 255, B: 255, A: tt.textureAlpha})
		mask := newMaskNRGBA(4, 4, tt.maskAlpha)
		mat, err := dualgrid.NewMaterialFromMask(1, texture, mask, dualgrid.VariantMap{})
		if err != nil {
			return err
		}
		r, _, _, a := mat.Texture.At(0, 0).RGBA()
		gotAlpha := uint8(a >> 8)
		if uint8Difference(gotAlpha, tt.expected) > 1 {
			return fmt.Errorf("%s: mask output alpha = %d, want %d", tt.name, gotAlpha, tt.expected)
		}
		gotRed := uint8(r >> 8)
		if uint8Difference(gotRed, tt.expected) > 1 {
			return fmt.Errorf("%s: premultiplied red = %d, want %d", tt.name, gotRed, tt.expected)
		}
	}
	return nil
}

func checkUnnormalizedLayerPixels() error {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	texture := image.NewRGBA(image.Rect(0, 0, 16*16, 16))
	fillRGBA(texture, texture.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
	dg.Layers = []dualgrid.Material{{Texture: texture}}
	renderer := NewRenderer(dg)
	defer renderer.Close()

	dst := ebiten.NewImage(32, 32)
	renderer.Draw(dst, image.Rect(0, 0, 32, 32), nil)
	r, g, b, a := dst.At(16, 16).RGBA()
	if r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
		return fmt.Errorf(
			"unnormalized layer pixel = (%04x, %04x, %04x, %04x), want opaque white",
			r,
			g,
			b,
			a,
		)
	}
	return nil
}

func checkNormalVariantPixels() error {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	sheet := image.NewRGBA(image.Rect(0, 0, 64, 80))
	fullCol, fullRow := dualgrid.SourceCell(dualgrid.Full)
	fillRGBA(sheet, image.Rect(fullCol*16, fullRow*16, (fullCol+1)*16, (fullRow+1)*16), color.RGBA{R: 255, G: 255, B: 255, A: 255})
	for col := range 4 {
		fillRGBA(sheet, image.Rect(col*16, 64, (col+1)*16, 80), color.RGBA{
			R: uint8(50 + col*40),
			G: uint8(100 + col*30),
			B: uint8(150 + col*20),
			A: 255,
		})
	}
	material, err := dualgrid.NewMaterialFromTilemap(16, sheet, dualgrid.VariantRows{4: {dualgrid.Full, dualgrid.Full, dualgrid.Full, dualgrid.Full}})
	if err != nil {
		return err
	}
	dg.AddMaterial(material)
	renderer := NewRenderer(dg)
	defer renderer.Close()

	dst := ebiten.NewImage(32, 32)
	renderer.Draw(dst, image.Rect(0, 0, 32, 32), nil)
	variants := material.VariantMap[dualgrid.Full]
	for tileY := range 2 {
		for tileX := range 2 {
			tileHash := uint32(tileX)*7919 + uint32(tileY)*6151
			slot := variants[tileHash%uint32(len(variants))]
			want := material.Texture.At(slot*16+8, 8)
			if got := dst.At(tileX*16+8, tileY*16+8); got != want {
				return fmt.Errorf("normal tile (%d,%d) color = %v, want variant %d color %v", tileX, tileY, got, slot, want)
			}
		}
	}
	return nil
}

func checkCellOverlayPixels() error {
	dg := dualgrid.NewDualGrid(1, 1, 16, 2)
	dg.AddMaterial(dualgrid.Material{Texture: image.NewRGBA(image.Rect(0, 0, 256, 16))})
	dg.AddMaterial(dualgrid.Material{Texture: image.NewRGBA(image.Rect(0, 0, 256, 16))})

	overlaySheet := image.NewRGBA(image.Rect(0, 0, 64, 64))
	fillRGBA(overlaySheet, overlaySheet.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
	overlay, err := dualgrid.NewMaterialFromTilemap(16, overlaySheet, dualgrid.VariantMap{})
	if err != nil {
		return err
	}
	overlay.CellOverlay = true
	dg.AddMaterial(overlay)
	renderer := NewRenderer(dg)
	defer renderer.Close()

	dst := ebiten.NewImage(32, 32)
	renderer.Draw(dst, image.Rect(0, 0, 32, 32), nil)
	tests := []struct {
		name      string
		point     image.Point
		wantWhite bool
	}{
		{name: "cell top left", point: image.Pt(8, 8), wantWhite: true},
		{name: "cell center", point: image.Pt(12, 12), wantWhite: true},
		{name: "cell bottom right", point: image.Pt(23, 23), wantWhite: true},
		{name: "left margin", point: image.Pt(7, 12), wantWhite: true},
		{name: "top margin", point: image.Pt(12, 7), wantWhite: true},
		{name: "right margin", point: image.Pt(24, 12), wantWhite: true},
		{name: "bottom margin", point: image.Pt(12, 24), wantWhite: true},
	}
	for _, tt := range tests {
		r, g, b, a := dst.At(tt.point.X, tt.point.Y).RGBA()
		expected := uint32(0)
		if tt.wantWhite {
			expected = 0xffff
		}
		if r != expected || g != expected || b != expected || a != expected {
			return fmt.Errorf(
				"%s: pixel = (%04x, %04x, %04x, %04x), want %04x",
				tt.name,
				r,
				g,
				b,
				a,
				expected,
			)
		}
	}
	return nil
}

func checkCellOverlayVariantPixels() error {
	dg := dualgrid.NewDualGrid(4, 1, 16, 2)
	dg.AddMaterial(dualgrid.Material{Texture: image.NewRGBA(image.Rect(0, 0, 256, 16))})
	dg.AddMaterial(dualgrid.Material{Texture: image.NewRGBA(image.Rect(0, 0, 256, 16))})

	sheet := image.NewRGBA(image.Rect(0, 0, 64, 80))
	setCell := func(col, row int, c color.RGBA) {
		fillRGBA(sheet, image.Rect(col*16, row*16, (col+1)*16, (row+1)*16), c)
	}
	fullCol, fullRow := dualgrid.SourceCell(dualgrid.Full)
	setCell(fullCol, fullRow, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	setCell(0, 4, color.RGBA{R: 255, A: 255})
	setCell(1, 4, color.RGBA{G: 255, A: 255})
	setCell(2, 4, color.RGBA{B: 255, A: 255})
	setCell(3, 4, color.RGBA{R: 255, G: 255, A: 255})
	overlay, err := dualgrid.NewMaterialFromTilemap(
		16,
		sheet,
		dualgrid.VariantRows{4: {dualgrid.Full, dualgrid.Full, dualgrid.Full, dualgrid.Full}},
	)
	if err != nil {
		return err
	}
	overlay.CellOverlay = true
	dg.AddMaterial(overlay)
	renderer := NewRenderer(dg)
	defer renderer.Close()

	dst := ebiten.NewImage(80, 32)
	renderer.Draw(dst, image.Rect(0, 0, 80, 32), nil)
	variants := overlay.VariantMap[dualgrid.Full]
	for x := range 4 {
		tileHash := uint32(x) * 7919
		slot := variants[tileHash%uint32(len(variants))]
		expected := overlay.Texture.At(slot*16+8, 8)
		got := dst.At(x*16+16, 16)
		if got != expected {
			return fmt.Errorf("overlay cell %d color = %v, want variant %d color %v", x, got, slot, expected)
		}
	}
	return nil
}

func checkCellOverlayOverhangPixels() error {
	tests := []struct {
		name    string
		originY int
		point   image.Point
	}{
		{name: "upward", originY: 32, point: image.Pt(16, 16)},
		{name: "downward", originY: 16, point: image.Pt(16, 55)},
	}
	for _, tt := range tests {
		dg := dualgrid.NewDualGrid(1, 3, 16, 0)
		dg.AddMaterial(dualgrid.Material{Texture: image.NewRGBA(image.Rect(0, 0, 256, 16))})
		sheet := image.NewRGBA(image.Rect(0, 0, 64, 128))
		fillRGBA(sheet, sheet.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
		overlay, err := dualgrid.NewMaterialFromTilemap(
			16,
			sheet,
			nil,
			dualgrid.WithCellSize(16, 32),
			dualgrid.WithOrigin(8, tt.originY),
		)
		if err != nil {
			return err
		}
		overlay.CellOverlay = true
		dg.AddMaterial(overlay)
		dg.SetCell(0, 1, 1)
		renderer := NewRenderer(dg)
		dst := ebiten.NewImage(32, 64)
		renderer.Draw(dst, image.Rect(0, 0, 32, 64), nil)
		renderer.Close()
		r, g, b, a := dst.At(tt.point.X, tt.point.Y).RGBA()
		if r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
			return fmt.Errorf(
				"%s overlay overhang pixel = (%04x, %04x, %04x, %04x), want opaque white",
				tt.name,
				r,
				g,
				b,
				a,
			)
		}
	}
	return nil
}

func checkAutoCapOverlayPixels() error {
	newGrid := func() (*dualgrid.DualGrid, error) {
		dg := dualgrid.NewDualGrid(6, 4, 16, 2)
		dg.AddMaterial(dualgrid.Material{Texture: image.NewRGBA(image.Rect(0, 0, 256, 16))})

		wallSheet := image.NewRGBA(image.Rect(0, 0, 64, 64))
		fillRGBA(wallSheet, wallSheet.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
		wall, err := dualgrid.NewMaterialFromTilemap(16, wallSheet, nil)
		if err != nil {
			return nil, err
		}
		wall.AutoCap = true
		dg.AddMaterial(wall)

		overlaySheet := image.NewRGBA(image.Rect(0, 0, 64, 64))
		fillRGBA(overlaySheet, overlaySheet.Bounds(), color.RGBA{A: 255})
		overlay, err := dualgrid.NewMaterialFromTilemap(16, overlaySheet, nil)
		if err != nil {
			return nil, err
		}
		overlay.CellOverlay = true
		dg.AddMaterial(overlay)
		return dg, nil
	}
	assertPixel := func(dg *dualgrid.DualGrid, point image.Point, wantWhite bool) error {
		renderer := NewRenderer(dg)
		defer renderer.Close()
		dst := ebiten.NewImage(96, 80)
		renderer.Draw(dst, image.Rect(0, 0, 96, 80), nil)
		r, g, b, a := dst.At(point.X*16+16, point.Y*16+16).RGBA()
		expected := uint32(0)
		if wantWhite {
			expected = 0xffff
		}
		if r != expected || g != expected || b != expected || a != 0xffff {
			return fmt.Errorf(
				"auto-cap cell %v pixel = (%04x, %04x, %04x, %04x), want RGB %04x",
				point,
				r,
				g,
				b,
				a,
				expected,
			)
		}
		return nil
	}

	north, err := newGrid()
	if err != nil {
		return err
	}
	north.SetCell(0, 2, 1)
	if err := assertPixel(north, image.Pt(0, 1), true); err != nil {
		return fmt.Errorf("north cap: %w", err)
	}

	south, err := newGrid()
	if err != nil {
		return err
	}
	for x := range 4 {
		south.SetCell(x, 1, 0)
	}
	for x := 1; x <= 3; x++ {
		south.SetCell(x, 2, 1)
	}
	if err := assertPixel(south, image.Pt(2, 2), false); err != nil {
		return fmt.Errorf("trimmed south cap: %w", err)
	}
	if err := assertPixel(south, image.Pt(1, 2), true); err != nil {
		return fmt.Errorf("south cap corner: %w", err)
	}
	return nil
}

func checkChunkSeamPixels() error {
	dg := dualgrid.NewDualGrid(65, 65, 2, 0)
	texture := image.NewRGBA(image.Rect(0, 0, 16*2, 2))
	fillRGBA(texture, texture.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
	dg.AddMaterial(dualgrid.Material{Texture: texture})
	blackTexture := image.NewRGBA(image.Rect(0, 0, 16*2, 2))
	fillRGBA(blackTexture, blackTexture.Bounds(), color.RGBA{A: 255})
	dg.AddMaterial(dualgrid.Material{Texture: blackTexture})
	renderer := NewRenderer(dg)
	defer renderer.Close()

	const (
		left = 60
		top  = 60
		size = 70
	)
	dst := ebiten.NewImage(size, size)
	view := image.Rect(left, top, left+size, top+size)
	var opts ebiten.DrawImageOptions
	opts.GeoM.Translate(-left, -top)
	renderer.Draw(dst, view, &opts)

	for _, point := range []image.Point{
		{X: 0, Y: 0},
		{X: 3, Y: 3},
		{X: 4, Y: 4},
		{X: 5, Y: 5},
		{X: 68, Y: 4},
		{X: 4, Y: 68},
		{X: 69, Y: 69},
	} {
		r, g, b, a := dst.At(point.X, point.Y).RGBA()
		if r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
			return fmt.Errorf("pixel %v = (%04x, %04x, %04x, %04x), want opaque white", point, r, g, b, a)
		}
	}

	dg.SetCell(32, 32, 1)
	dg.MarkRegionDirty(32, 32, 1, 1)
	renderer.Draw(dst, view, &opts)
	r, g, b, a := dst.At(5, 5).RGBA()
	if r != 0 || g != 0 || b != 0 || a != 0xffff {
		return fmt.Errorf("painted pixel = (%04x, %04x, %04x, %04x), want opaque black", r, g, b, a)
	}

	dg.SetCell(32, 32, 0)
	dg.MarkRegionDirty(32, 32, 1, 1)
	renderer.Draw(dst, view, &opts)
	r, g, b, a = dst.At(5, 5).RGBA()
	if r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
		return fmt.Errorf("erased pixel = (%04x, %04x, %04x, %04x), want opaque white", r, g, b, a)
	}
	return nil
}

func checkTallChunkBorderPixels() error {
	dg := dualgrid.NewDualGrid(64, 64, 2, 0)
	baseTexture := image.NewRGBA(image.Rect(0, 0, 16*2, 2))
	fillRGBA(baseTexture, baseTexture.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
	dg.AddMaterial(dualgrid.Material{Texture: baseTexture})

	wallSheet := image.NewRGBA(image.Rect(0, 0, 4*2, 4*4))
	fillRGBA(wallSheet, wallSheet.Bounds(), color.RGBA{A: 255})
	wall, err := dualgrid.NewMaterialFromTilemap(
		2,
		wallSheet,
		dualgrid.VariantMap{},
		dualgrid.WithCellSize(2, 4),
	)
	if err != nil {
		return err
	}
	dg.AddMaterial(wall)
	dg.SetCell(32, 32, 1)
	renderer := NewRenderer(dg)
	defer renderer.Close()

	const (
		left = 60
		top  = 58
	)
	dst := ebiten.NewImage(12, 16)
	view := image.Rect(left, top, 72, 74)
	var opts ebiten.DrawImageOptions
	opts.GeoM.Translate(-left, -top)
	renderer.Draw(dst, view, &opts)

	tests := []struct {
		name      string
		worldX    int
		worldY    int
		wantWhite bool
	}{
		{name: "above overhang", worldX: 64, worldY: 61, wantWhite: true},
		{name: "top of overhang", worldX: 64, worldY: 62},
		{name: "overhang above base chunk", worldX: 64, worldY: 63},
		{name: "bottom anchored base", worldX: 64, worldY: 65},
		{name: "unpainted neighboring column", worldX: 60, worldY: 62, wantWhite: true},
	}
	for _, tt := range tests {
		r, g, b, a := dst.At(tt.worldX-left, tt.worldY-top).RGBA()
		expected := uint32(0)
		if tt.wantWhite {
			expected = 0xffff
		}
		if r != expected || g != expected || b != expected || a != 0xffff {
			return fmt.Errorf(
				"%s: pixel = (%04x, %04x, %04x, %04x), want RGB %04x and opaque alpha",
				tt.name,
				r,
				g,
				b,
				a,
				expected,
			)
		}
	}
	return nil
}

func checkDownwardChunkBorderPixels() error {
	dg := dualgrid.NewDualGrid(64, 64, 2, 0)
	baseTexture := image.NewRGBA(image.Rect(0, 0, 16*2, 2))
	dg.AddMaterial(dualgrid.Material{Texture: baseTexture})

	wallSheet := image.NewRGBA(image.Rect(0, 0, 4*2, 4*4))
	col, row := dualgrid.SourceCell(dualgrid.OuterBR)
	fillRGBA(wallSheet, image.Rect(col*2, row*4, (col+1)*2, (row+1)*4), color.RGBA{A: 255})
	wall, err := dualgrid.NewMaterialFromTilemap(
		2,
		wallSheet,
		dualgrid.VariantMap{},
		dualgrid.WithCellSize(2, 4),
		dualgrid.WithOrigin(1, 2),
	)
	if err != nil {
		return err
	}
	dg.AddMaterial(wall)
	dg.SetCell(32, 31, 1)
	renderer := NewRenderer(dg)
	defer renderer.Close()

	const (
		left = 60
		top  = 58
	)
	dst := ebiten.NewImage(12, 12)
	view := image.Rect(left, top, 72, 70)
	var opts ebiten.DrawImageOptions
	opts.GeoM.Translate(-left, -top)
	renderer.Draw(dst, view, &opts)

	tests := []struct {
		name      string
		worldY    int
		wantBlack bool
	}{
		{name: "above sprite", worldY: 61},
		{name: "sprite top", worldY: 62, wantBlack: true},
		{name: "base chunk bottom", worldY: 63, wantBlack: true},
		{name: "downward overhang", worldY: 64, wantBlack: true},
		{name: "downward overhang bottom", worldY: 65, wantBlack: true},
		{name: "below sprite", worldY: 66},
	}
	for _, tt := range tests {
		r, g, b, a := dst.At(64-left, tt.worldY-top).RGBA()
		expectedAlpha := uint32(0)
		if tt.wantBlack {
			expectedAlpha = 0xffff
		}
		if r != 0 || g != 0 || b != 0 || a != expectedAlpha {
			return fmt.Errorf(
				"%s: pixel = (%04x, %04x, %04x, %04x), want black with alpha %04x",
				tt.name,
				r,
				g,
				b,
				a,
				expectedAlpha,
			)
		}
	}
	return nil
}

func checkLargeOverhangCullingPixels() error {
	tests := []struct {
		name    string
		cellY   int
		originY int
		view    image.Rectangle
		point   image.Point
	}{
		{
			name:    "upward overhang beyond chunk margin",
			cellY:   82,
			originY: 164,
			view:    image.Rect(60, 0, 72, 12),
			point:   image.Pt(4, 4),
		},
		{
			name:    "downward overhang beyond chunk margin",
			cellY:   13,
			originY: 2,
			view:    image.Rect(60, 184, 72, 194),
			point:   image.Pt(4, 4),
		},
	}
	for _, tt := range tests {
		dg := dualgrid.NewDualGrid(64, 96, 2, 0)
		dg.AddMaterial(dualgrid.Material{Texture: image.NewRGBA(image.Rect(0, 0, 32, 2))})
		sheet := image.NewRGBA(image.Rect(0, 0, 8, 656))
		fillRGBA(sheet, sheet.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
		wall, err := dualgrid.NewMaterialFromTilemap(
			2,
			sheet,
			nil,
			dualgrid.WithCellSize(2, 164),
			dualgrid.WithOrigin(1, tt.originY),
		)
		if err != nil {
			return err
		}
		dg.AddMaterial(wall)
		dg.SetCell(32, tt.cellY, 1)
		renderer := NewRenderer(dg)
		dst := ebiten.NewImage(12, tt.view.Dy())
		opts := &ebiten.DrawImageOptions{}
		opts.GeoM.Translate(-float64(tt.view.Min.X), -float64(tt.view.Min.Y))
		renderer.Draw(dst, tt.view, opts)
		renderer.Close()
		r, g, b, a := dst.At(tt.point.X, tt.point.Y).RGBA()
		if r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
			return fmt.Errorf(
				"%s pixel = (%04x, %04x, %04x, %04x), want opaque white",
				tt.name,
				r,
				g,
				b,
				a,
			)
		}
	}
	return nil
}

func checkWorldBoundsPixels() error {
	tests := []struct {
		name         string
		originY      int
		bottomInside int
	}{
		{name: "upward overhang", originY: 40, bottomInside: 23},
		{name: "downward overhang", originY: 16, bottomInside: 47},
	}
	margins := []struct {
		name    string
		outside image.Point
		inside  image.Point
	}{
		{name: "top", outside: image.Pt(32, 15), inside: image.Pt(32, 16)},
		{name: "bottom", outside: image.Pt(32, 48)},
		{name: "left", outside: image.Pt(15, 32), inside: image.Pt(16, 32)},
		{name: "right", outside: image.Pt(48, 32), inside: image.Pt(47, 32)},
	}
	for _, tt := range tests {
		dg := dualgrid.NewDualGrid(1, 1, 16, 0)
		sheet := image.NewRGBA(image.Rect(0, 0, 64, 128))
		fillRGBA(sheet, sheet.Bounds(), color.RGBA{R: 255, G: 255, B: 255, A: 255})
		material, err := dualgrid.NewMaterialFromTilemap(
			16,
			sheet,
			nil,
			dualgrid.WithCellSize(16, 32),
			dualgrid.WithOrigin(8, tt.originY),
		)
		if err != nil {
			return err
		}
		dg.AddMaterial(material)
		renderer := NewRenderer(dg)
		dst := ebiten.NewImage(64, 64)
		var opts ebiten.DrawImageOptions
		opts.GeoM.Translate(16, 16)
		renderer.Draw(dst, image.Rect(-16, -16, 48, 48), &opts)
		renderer.Close()
		for _, margin := range margins {
			inside := margin.inside
			if margin.name == "bottom" {
				inside = image.Pt(32, tt.bottomInside)
			}
			_, _, _, a := dst.At(margin.outside.X, margin.outside.Y).RGBA()
			if a != 0 {
				return fmt.Errorf("%s %s outside pixel alpha = %04x, want 0", tt.name, margin.name, a)
			}
			r, g, b, a := dst.At(inside.X, inside.Y).RGBA()
			if r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
				return fmt.Errorf(
					"%s %s inside pixel = (%04x, %04x, %04x, %04x), want opaque white",
					tt.name,
					margin.name,
					r,
					g,
					b,
					a,
				)
			}
		}
	}
	return nil
}

func checkDebugPixels() error {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	renderer := NewRenderer(dg)
	defer renderer.Close()
	dst := ebiten.NewImage(514, 514)
	renderer.DrawDebug(dst, image.Rect(0, 0, 514, 514), nil)

	materialColor := dualgrid.DebugMaterialColor(0)
	foundMaterialBorder := false
	for y := 8; y < 24; y++ {
		for x := 6; x <= 9; x++ {
			if got := dst.At(x, y).(color.RGBA); got == materialColor {
				foundMaterialBorder = true
			}
		}
	}
	if !foundMaterialBorder {
		return fmt.Errorf("cell border color %v was not drawn", materialColor)
	}
	foundChunkBorder := false
	for y := 0; y < 514; y++ {
		for x := 510; x < 514; x++ {
			if got := dst.At(x, y).(color.RGBA); got == dualgrid.DebugChunkBorderColor {
				foundChunkBorder = true
			}
		}
	}
	if !foundChunkBorder {
		return fmt.Errorf("chunk border color %v was not drawn", dualgrid.DebugChunkBorderColor)
	}

	largeGrid := dualgrid.NewDualGrid(512, 512, 16, 0)
	largeRenderer := NewRenderer(largeGrid)
	defer largeRenderer.Close()
	largeDst := ebiten.NewImage(128, 128)
	var largeOpts ebiten.DrawImageOptions
	largeOpts.GeoM.Scale(1.0/64, 1.0/64)
	worldSize := 512 * 16
	largeRenderer.DrawDebug(largeDst, image.Rect(0, 0, worldSize, worldSize), &largeOpts)
	foundChunkBorder = false
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			got := largeDst.At(x, y).(color.RGBA)
			if got == materialColor {
				return fmt.Errorf("zoomed-out debug view drew material cell borders")
			}
			if got == dualgrid.DebugChunkBorderColor {
				foundChunkBorder = true
			}
		}
	}
	if !foundChunkBorder {
		return fmt.Errorf("zoomed-out debug view did not draw chunk borders")
	}
	return nil
}

func checkRendererCacheLifecycle() error {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	red := image.NewRGBA(image.Rect(0, 0, 256, 16))
	fillRGBA(red, red.Bounds(), color.RGBA{R: 255, A: 255})
	dg.AddMaterial(dualgrid.Material{Name: "mat", Texture: red})
	renderer := NewRenderer(dg)
	dst := ebiten.NewImage(32, 32)
	view := image.Rect(0, 0, 32, 32)
	renderer.Draw(dst, view, nil)
	if got := dst.At(16, 16); got != (color.RGBA{R: 255, A: 255}) {
		return fmt.Errorf("initial material pixel = %v, want red", got)
	}
	if len(renderer.chunks) != 1 || len(renderer.textures) != 1 {
		return fmt.Errorf("initial cache sizes = chunks %d textures %d, want 1 and 1", len(renderer.chunks), len(renderer.textures))
	}
	chunkImage := renderer.chunks[image.Pt(0, 0)].image

	blue := image.NewRGBA(image.Rect(0, 0, 256, 16))
	fillRGBA(blue, blue.Bounds(), color.RGBA{B: 255, A: 255})
	dg.AddMaterial(dualgrid.Material{Name: "mat", Texture: blue})
	renderer.Draw(dst, view, nil)
	if got := dst.At(16, 16); got != (color.RGBA{B: 255, A: 255}) {
		return fmt.Errorf("replaced material pixel = %v, want blue", got)
	}
	if len(renderer.textures) != 1 {
		return fmt.Errorf("stale texture cache entries = %d, want 1", len(renderer.textures))
	}
	if got := renderer.chunks[image.Pt(0, 0)].image; got != chunkImage {
		return errors.New("dirty redraw did not reuse the cached chunk image")
	}

	wide := dualgrid.NewDualGrid(70, 1, 16, 0)
	wide.AddMaterial(dualgrid.Material{Texture: red})
	wideRenderer := NewRenderer(wide)
	viewport := ebiten.NewImage(64, 64)
	wideRenderer.Draw(viewport, image.Rect(0, 0, 64, 64), nil)
	first := wideRenderer.chunks[image.Pt(0, 0)]
	if first == nil {
		return errors.New("initial viewport did not create chunk (0,0)")
	}
	firstImage := first.image
	wideRenderer.Draw(viewport, image.Rect(1024, 0, 1088, 64), nil)
	reusedChunk := wideRenderer.chunks[image.Pt(2, 0)]
	if reusedChunk == nil || reusedChunk.image != firstImage {
		return errors.New("pooled chunk image was not reused for the new visible chunk")
	}
	wideRenderer.Draw(viewport, image.Rect(0, 0, 64, 64), nil)
	reused := wideRenderer.chunks[image.Pt(0, 0)]
	if reused == nil || reused.image != firstImage {
		return errors.New("pooled chunk image was not reused when scrolling back")
	}
	wideRenderer.Close()
	if len(wideRenderer.chunks) != 0 || len(wideRenderer.chunkPool) != 0 || len(wideRenderer.textures) != 0 {
		return errors.New("Close did not clear renderer caches")
	}
	wideRenderer.Draw(viewport, image.Rect(0, 0, 64, 64), nil)
	if got := viewport.At(16, 16); got != (color.RGBA{R: 255, A: 255}) {
		return fmt.Errorf("pixel after Close and redraw = %v, want red", got)
	}
	wideRenderer.Close()
	renderer.Close()
	return nil
}

func checkCPURendererParity() error {
	dg := dualgrid.NewDualGrid(8, 6, 16, 0)
	texture := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			texture.SetNRGBA(x, y, color.NRGBA{R: 200, G: 120, B: 40, A: 255})
		}
	}
	mask := newMaskNRGBA(64, 64, 128)
	floor, err := dualgrid.NewMaterialFromMask(16, texture, mask, nil)
	if err != nil {
		return err
	}
	dg.AddMaterial(floor)

	sheet := image.NewRGBA(image.Rect(0, 0, 64, 80))
	fillRGBA(sheet, sheet.Bounds(), color.RGBA{R: 180, G: 70, B: 90, A: 255})
	for col := range 4 {
		fillRGBA(sheet, image.Rect(col*16, 64, (col+1)*16, 80), color.RGBA{
			R: uint8(60 + col*40),
			G: uint8(120 + col*25),
			B: uint8(200 - col*30),
			A: 255,
		})
	}
	overlay, err := dualgrid.NewMaterialFromTilemap(
		16,
		sheet,
		dualgrid.VariantRows{4: {dualgrid.Full, dualgrid.Full, dualgrid.Full, dualgrid.Full}},
	)
	if err != nil {
		return err
	}
	overlay.CellOverlay = true
	overlayType := dg.AddMaterial(overlay)

	wallSheet := image.NewRGBA(image.Rect(0, 0, 64, 128))
	fillRGBA(wallSheet, wallSheet.Bounds(), color.RGBA{R: 230, G: 230, B: 245, A: 255})
	wall, err := dualgrid.NewMaterialFromTilemap(
		16,
		wallSheet,
		nil,
		dualgrid.WithCellSize(16, 32),
	)
	if err != nil {
		return err
	}
	wallType := dg.AddMaterial(wall)
	for x := 1; x < 7; x++ {
		dg.SetCell(x, 2, overlayType)
	}
	for x := 2; x < 6; x++ {
		dg.SetCell(x, 3, wallType)
	}
	dg.MarkDirty()

	world := dg.WorldBounds()
	ebitenRenderer := NewRenderer(dg)
	ebitenImage := ebiten.NewImage(world.Dx(), world.Dy())
	ebitenRenderer.Draw(ebitenImage, world, nil)
	ebitenRenderer.Close()
	ebitenPixels := make([]byte, world.Dx()*world.Dy()*4)
	ebitenImage.ReadPixels(ebitenPixels)

	cpuRenderer := cpurender.NewRenderer(dg)
	cpuImage := cpuRenderer.RenderWorld()
	cpuRenderer.Close()
	if cpuImage.Bounds().Size() != world.Size() {
		return fmt.Errorf("CPU render size = %v, want %v", cpuImage.Bounds().Size(), world.Size())
	}
	for y := range world.Dy() {
		for x := range world.Dx() {
			ei := y*world.Dx()*4 + x*4
			ci := y*cpuImage.Stride + x*4
			for channel := range 4 {
				if diff := uint8Difference(ebitenPixels[ei+channel], cpuImage.Pix[ci+channel]); diff > 1 {
					return fmt.Errorf(
						"CPU/Ebiten pixel (%d,%d) channel %d = %d vs %d (diff %d)",
						x, y, channel, cpuImage.Pix[ci+channel], ebitenPixels[ei+channel], diff,
					)
				}
			}
		}
	}
	return nil
}

func uint8Difference(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
