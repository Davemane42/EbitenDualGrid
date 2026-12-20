package image

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	dualgrid "github.com/davemane42/EbitenDualGrid"
)

func solidStrip(tileSize int, c color.RGBA) *image.RGBA {
	texture := image.NewRGBA(image.Rect(0, 0, 16*tileSize, tileSize))
	draw.Draw(texture, texture.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	return texture
}

func TestRenderWorldBasic(t *testing.T) {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	dg.AddMaterial(dualgrid.Material{Texture: solidStrip(16, color.RGBA{R: 255, A: 255})})
	renderer := NewRenderer(dg)
	defer renderer.Close()

	got := renderer.RenderWorld()
	if got.Bounds() != image.Rect(0, 0, 32, 32) {
		t.Fatalf("render bounds = %v, want 32x32", got.Bounds())
	}
	for y := range 32 {
		for x := range 32 {
			if pixel := got.RGBAAt(x, y); pixel != (color.RGBA{R: 255, A: 255}) {
				t.Fatalf("pixel (%d,%d) = %v, want red", x, y, pixel)
			}
		}
	}
}

func TestRenderClipsOverhangToWorldBounds(t *testing.T) {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	sheet := image.NewRGBA(image.Rect(0, 0, 64, 128))
	draw.Draw(sheet, sheet.Bounds(), image.NewUniform(color.RGBA{R: 255, G: 255, B: 255, A: 255}), image.Point{}, draw.Src)
	material, err := dualgrid.NewMaterialFromTilemap(
		16,
		sheet,
		nil,
		dualgrid.WithCellSize(16, 32),
		dualgrid.WithOrigin(8, 40),
	)
	if err != nil {
		t.Fatal(err)
	}
	dg.AddMaterial(material)
	renderer := NewRenderer(dg)
	defer renderer.Close()

	got := renderer.Render(image.Rect(-16, -16, 48, 48))
	if got.Bounds() != image.Rect(0, 0, 64, 64) {
		t.Fatalf("viewport bounds = %v, want 64x64", got.Bounds())
	}
	if pixel := got.RGBAAt(15, 32); pixel.A != 0 {
		t.Fatalf("outside world pixel = %v, want transparent", pixel)
	}
	if pixel := got.RGBAAt(16, 32); pixel != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("inside world pixel = %v, want opaque white", pixel)
	}
}

func TestDrawIntoExistingTargetPreservesOutsideWorld(t *testing.T) {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	dg.AddMaterial(dualgrid.Material{Texture: solidStrip(16, color.RGBA{R: 255, A: 255})})
	renderer := NewRenderer(dg)
	defer renderer.Close()

	dst := image.NewRGBA(image.Rect(0, 0, 64, 64))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{B: 255, A: 255}), image.Point{}, draw.Src)
	renderer.Draw(dst, image.Rect(-16, -16, 48, 48))
	if pixel := dst.RGBAAt(15, 32); pixel != (color.RGBA{B: 255, A: 255}) {
		t.Fatalf("outside-world pixel = %v, want preserved blue", pixel)
	}
	if pixel := dst.RGBAAt(16, 32); pixel != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("inside-world pixel = %v, want red", pixel)
	}
	if pixel := dst.RGBAAt(48, 32); pixel != (color.RGBA{B: 255, A: 255}) {
		t.Fatalf("right outside-world pixel = %v, want preserved blue", pixel)
	}
}

func TestRenderInvalidatesReplacedMaterialAndKeepsChunkImage(t *testing.T) {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	red := solidStrip(16, color.RGBA{R: 255, A: 255})
	dg.AddMaterial(dualgrid.Material{Name: "mat", Texture: red})
	renderer := NewRenderer(dg)
	defer renderer.Close()

	got := renderer.RenderWorld()
	if pixel := got.RGBAAt(16, 16); pixel != (color.RGBA{R: 255, A: 255}) {
		t.Fatalf("initial pixel = %v, want red", pixel)
	}
	chunkImage := renderer.chunks[image.Pt(0, 0)].image

	blue := solidStrip(16, color.RGBA{B: 255, A: 255})
	dg.AddMaterial(dualgrid.Material{Name: "mat", Texture: blue})
	got = renderer.RenderWorld()
	if pixel := got.RGBAAt(16, 16); pixel != (color.RGBA{B: 255, A: 255}) {
		t.Fatalf("replaced pixel = %v, want blue", pixel)
	}
	if renderer.chunks[image.Pt(0, 0)].image != chunkImage {
		t.Fatal("dirty redraw did not reuse the chunk image buffer")
	}
}

func TestRenderCloseClearsCache(t *testing.T) {
	dg := dualgrid.NewDualGrid(1, 1, 16, 0)
	dg.AddMaterial(dualgrid.Material{Texture: solidStrip(16, color.RGBA{G: 255, A: 255})})
	renderer := NewRenderer(dg)
	_ = renderer.RenderWorld()
	renderer.Close()
	if len(renderer.chunks) != 0 {
		t.Fatalf("Close left %d cached chunks", len(renderer.chunks))
	}
}
