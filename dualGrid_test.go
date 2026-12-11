package dualgrid

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestMarshalUnmarshalMaterialNames(t *testing.T) {
	src := DualGrid{
		TileSize:        16,
		DefaultMaterial: 1,
		Layers: []Material{
			{Name: "grass"},
			{Name: "stone"},
		},
		WorldGrid: NewGrid(2, 2),
	}
	src.SetCell(0, 0, 1)

	data, err := src.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	dst, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if !dst.HasMaterialName("grass") || !dst.HasMaterialName("stone") {
		t.Fatalf("material names not restored: %v", dst.GetMaterialNames())
	}
	if dst.Layers[0].Name != "grass" || dst.Layers[1].Name != "stone" {
		t.Fatalf("layer names = %q, %q", dst.Layers[0].Name, dst.Layers[1].Name)
	}
	if dst.Layers[0].Texture != nil || dst.Layers[1].Texture != nil {
		t.Fatal("unmarshaled materials should start empty")
	}
	if got := dst.GetCell(0, 0); got != 1 {
		t.Fatalf("cell = %d, want 1", got)
	}
	if dst.TileSize != src.TileSize {
		t.Fatalf("tile size = %d, want %d", dst.TileSize, src.TileSize)
	}
	if dst.DefaultMaterial != src.DefaultMaterial {
		t.Fatalf("default material = %d, want %d", dst.DefaultMaterial, src.DefaultMaterial)
	}
	if dst.WorldGrid.Width != 2 || dst.WorldGrid.Height != 2 {
		t.Fatalf("grid dimensions = %dx%d, want 2x2", dst.WorldGrid.Width, dst.WorldGrid.Height)
	}
}

func TestUnmarshalRejectsInvalidData(t *testing.T) {
	tests := []struct {
		name  string
		state serializedGrid
	}{
		{
			name:  "unsupported version",
			state: serializedGrid{Version: SerializationVersion + 1},
		},
		{
			name: "negative dimensions",
			state: serializedGrid{
				Version: SerializationVersion,
				Grid:    Grid{Width: -1},
			},
		},
		{
			name: "cell count mismatch",
			state: serializedGrid{
				Version: SerializationVersion,
				Grid:    Grid{Width: 1, Height: 2, Cells: []TileType{0}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var data bytes.Buffer
			if err := gob.NewEncoder(&data).Encode(tt.state); err != nil {
				t.Fatal(err)
			}
			if _, err := Unmarshal(data.Bytes()); err == nil {
				t.Fatal("Unmarshal succeeded, want error")
			}
		})
	}

	t.Run("truncated data", func(t *testing.T) {
		if _, err := Unmarshal([]byte{1}); err == nil {
			t.Fatal("Unmarshal succeeded, want error")
		}
	})
}

type renderPixelGame struct {
	err error
}

func (g *renderPixelGame) Update() error {
	g.err = errors.Join(
		checkMaskAlphaPixels(),
		checkChunkSeamPixels(),
		checkTallChunkBorderPixels(),
		checkDebugPixels(),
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
		texture := ebiten.NewImage(1, 1)
		texture.Fill(color.NRGBA{R: 255, G: 255, B: 255, A: tt.textureAlpha})
		mask := ebiten.NewImage(4, 4)
		mask.Fill(color.NRGBA{R: 255, G: 255, B: 255, A: tt.maskAlpha})
		mat, err := NewMaterialFromMask(1, texture, mask, VariantMap{})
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

func checkChunkSeamPixels() error {
	dg := NewDualGrid(65, 65, 2, 0)
	texture := ebiten.NewImage(16*2, 2)
	texture.Fill(color.RGBA{R: 255, G: 255, B: 255, A: 255})
	dg.AddMaterial(Material{Texture: texture})
	blackTexture := ebiten.NewImage(16*2, 2)
	blackTexture.Fill(color.RGBA{A: 255})
	dg.AddMaterial(Material{Texture: blackTexture})

	const (
		left = 60
		top  = 60
		size = 70
	)
	dst := ebiten.NewImage(size, size)
	view := image.Rect(left, top, left+size, top+size)
	var opts ebiten.DrawImageOptions
	opts.GeoM.Translate(-left, -top)
	dg.DrawTo(dst, view, &opts)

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
	dg.DrawTo(dst, view, &opts)
	r, g, b, a := dst.At(5, 5).RGBA()
	if r != 0 || g != 0 || b != 0 || a != 0xffff {
		return fmt.Errorf("painted pixel = (%04x, %04x, %04x, %04x), want opaque black", r, g, b, a)
	}

	dg.SetCell(32, 32, 0)
	dg.MarkRegionDirty(32, 32, 1, 1)
	dg.DrawTo(dst, view, &opts)
	r, g, b, a = dst.At(5, 5).RGBA()
	if r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
		return fmt.Errorf("erased pixel = (%04x, %04x, %04x, %04x), want opaque white", r, g, b, a)
	}
	return nil
}

func checkTallChunkBorderPixels() error {
	dg := NewDualGrid(64, 64, 2, 0)
	baseTexture := ebiten.NewImage(16*2, 2)
	baseTexture.Fill(color.RGBA{R: 255, G: 255, B: 255, A: 255})
	dg.AddMaterial(Material{Texture: baseTexture})

	wallSheet := ebiten.NewImage(4*2, 4*4)
	wallSheet.Fill(color.RGBA{A: 255})
	wall, err := NewMaterialFromTilemap(
		2,
		wallSheet,
		VariantMap{},
		WithCellSize(2, 4),
	)
	if err != nil {
		return err
	}
	dg.AddMaterial(wall)
	dg.SetCell(32, 32, 1)

	const (
		left = 60
		top  = 58
	)
	dst := ebiten.NewImage(12, 16)
	view := image.Rect(left, top, 72, 74)
	var opts ebiten.DrawImageOptions
	opts.GeoM.Translate(-left, -top)
	dg.DrawTo(dst, view, &opts)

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

func checkDebugPixels() error {
	dg := NewDualGrid(1, 1, 16, 0)
	dst := ebiten.NewImage(514, 514)
	dg.DrawDebugTo(dst, image.Rect(0, 0, 514, 514), nil)

	materialColor := debugMaterialColor(0)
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
			if got := dst.At(x, y).(color.RGBA); got == debugChunkBorderColor {
				foundChunkBorder = true
			}
		}
	}
	if !foundChunkBorder {
		return fmt.Errorf("chunk border color %v was not drawn", debugChunkBorderColor)
	}

	largeGrid := NewDualGrid(512, 512, 16, 0)
	largeDst := ebiten.NewImage(128, 128)
	var largeOpts ebiten.DrawImageOptions
	largeOpts.GeoM.Scale(1.0/64, 1.0/64)
	worldSize := 512 * 16
	largeGrid.DrawDebugTo(largeDst, image.Rect(0, 0, worldSize, worldSize), &largeOpts)
	foundChunkBorder = false
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			got := largeDst.At(x, y).(color.RGBA)
			if got == materialColor {
				return fmt.Errorf("zoomed-out debug view drew material cell borders")
			}
			if got == debugChunkBorderColor {
				foundChunkBorder = true
			}
		}
	}
	if !foundChunkBorder {
		return fmt.Errorf("zoomed-out debug view did not draw chunk borders")
	}
	return nil
}

func uint8Difference(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
