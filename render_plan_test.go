package dualgrid

import (
	"image"
	"testing"
)

func solidTexture(tileSize int) *image.RGBA {
	return image.NewRGBA(image.Rect(0, 0, 16*tileSize, tileSize))
}

func TestWorldBounds(t *testing.T) {
	dg := NewDualGrid(3, 2, 16, 0)
	if got, want := dg.WorldBounds(), image.Rect(0, 0, 64, 48); got != want {
		t.Fatalf("WorldBounds() = %v, want %v", got, want)
	}
}

func TestChunkRangeAndBoundsIncludeOverhang(t *testing.T) {
	dg := NewDualGrid(64, 64, 16, 0)
	if got, want := dg.ChunkBounds(image.Pt(0, 0)), image.Rect(0, 0, 512, 512); got != want {
		t.Fatalf("default ChunkBounds(0,0) = %v, want %v", got, want)
	}
	minChunk, maxChunk, ok := dg.ChunkRange(image.Rect(0, 0, 64, 64))
	if !ok || minChunk != image.Pt(0, 0) || maxChunk != image.Pt(1, 1) {
		t.Fatalf("ChunkRange = (%v, %v, %t), want ((0,0), (1,1), true)", minChunk, maxChunk, ok)
	}
	if _, _, ok := dg.ChunkRange(image.Rectangle{}); ok {
		t.Fatal("empty view reported visible chunks")
	}
	if _, _, ok := dg.ChunkRange(image.Rect(-1000, -1000, -900, -900)); ok {
		t.Fatal("out-of-range view reported visible chunks")
	}

	upward := Material{Texture: solidTexture(16), Width: 16, Height: 32, OriginX: 8, OriginY: 32}
	dg.AddMaterial(upward)
	if got, want := dg.ChunkBounds(image.Pt(0, 0)), image.Rect(0, -16, 512, 512); got != want {
		t.Fatalf("upward ChunkBounds(0,0) = %v, want %v", got, want)
	}
	downward := NewDualGrid(64, 64, 16, 0)
	downward.AddMaterial(Material{Texture: solidTexture(16), Width: 16, Height: 32, OriginX: 8, OriginY: 16})
	if got, want := downward.ChunkBounds(image.Pt(0, 0)), image.Rect(0, 0, 512, 528); got != want {
		t.Fatalf("downward ChunkBounds(0,0) = %v, want %v", got, want)
	}
}

func TestChunkRangeIncludesLargeOverhangChunks(t *testing.T) {
	dg := NewDualGrid(64, 96, 2, 0)
	upward := Material{Texture: solidTexture(2)}
	upward.normalize(2)
	upward.Width = 2
	upward.Height = 164
	upward.OriginX = 1
	upward.OriginY = 164
	dg.AddMaterial(upward)
	minChunk, maxChunk, ok := dg.ChunkRange(image.Rect(60, 0, 72, 12))
	if !ok || minChunk.Y != 0 || maxChunk.Y != 3 {
		t.Fatalf("upward overhang chunk range = (%v, %v, %t), want y 0..3", minChunk, maxChunk, ok)
	}

	down := NewDualGrid(64, 96, 2, 0)
	downMaterial := Material{Texture: solidTexture(2), Width: 2, Height: 164, OriginX: 1, OriginY: 2}
	down.AddMaterial(downMaterial)
	minChunk, maxChunk, ok = down.ChunkRange(image.Rect(60, 184, 72, 194))
	if !ok || minChunk.Y > 1 || maxChunk.Y < 3 {
		t.Fatalf("downward overhang chunk range = (%v, %v, %t), want chunks through y=3", minChunk, maxChunk, ok)
	}
}

func TestAppendChunkQuadsOrderAndWorldPositions(t *testing.T) {
	dg := NewDualGrid(1, 1, 16, 0)
	dg.AddMaterial(Material{Texture: solidTexture(16)})
	quads := dg.AppendChunkQuads(nil, image.Pt(0, 0))
	if len(quads) != 4 {
		t.Fatalf("quad count = %d, want 4", len(quads))
	}
	wantDst := []image.Rectangle{
		image.Rect(0, 0, 16, 16),
		image.Rect(16, 0, 32, 16),
		image.Rect(0, 16, 16, 32),
		image.Rect(16, 16, 32, 32),
	}
	for i, quad := range quads {
		if quad.Layer != 0 {
			t.Fatalf("quad %d layer = %d, want 0", i, quad.Layer)
		}
		if quad.Dst != wantDst[i] {
			t.Fatalf("quad %d Dst = %v, want %v", i, quad.Dst, wantDst[i])
		}
		wantSrc := image.Rect(int(MaskFull)*16, 0, (int(MaskFull)+1)*16, 16)
		if quad.Src != wantSrc {
			t.Fatalf("quad %d Src = %v, want %v", i, quad.Src, wantSrc)
		}
		if quad.Texture != dg.Layers[0].Texture {
			t.Fatalf("quad %d texture pointer mismatch", i)
		}
	}
}

func TestAppendChunkQuadsLayerOverlayAndOverhang(t *testing.T) {
	dg := NewDualGrid(4, 1, 16, 0)
	dg.AddMaterial(Material{Texture: solidTexture(16)})
	overlay := Material{Texture: solidTexture(16), CellOverlay: true}
	dg.AddMaterial(overlay)
	for x := range 4 {
		dg.SetCell(x, 0, 1)
	}
	quads := dg.AppendChunkQuads(nil, image.Pt(0, 0))
	var overlayQuads []Quad
	for _, quad := range quads {
		if quad.Layer == 1 {
			overlayQuads = append(overlayQuads, quad)
		}
	}
	if len(overlayQuads) != 4 {
		t.Fatalf("overlay quad count = %d, want 4", len(overlayQuads))
	}
	for x, quad := range overlayQuads {
		wantDst := image.Rect((x+1)*16, 16, (x+2)*16, 32)
		if quad.Dst != wantDst {
			t.Fatalf("overlay quad %d Dst = %v, want %v", x, quad.Dst, wantDst)
		}
		wantSrc := image.Rect(int(MaskFull)*16, 0, (int(MaskFull)+1)*16, 16)
		if quad.Src != wantSrc {
			t.Fatalf("overlay quad %d Src = %v, want %v", x, quad.Src, wantSrc)
		}
	}

	tall := NewDualGrid(1, 1, 16, 0)
	tall.AddMaterial(Material{
		Texture: solidTexture(16),
		Width:   16,
		Height:  32,
		OriginX: 8,
		OriginY: 32,
	})
	tallQuads := tall.AppendChunkQuads(nil, image.Pt(0, 0))
	if len(tallQuads) == 0 {
		t.Fatal("tall material produced no quads")
	}
	if got, want := tallQuads[0].Dst, image.Rect(0, -16, 16, 16); got != want {
		t.Fatalf("tall top-left quad Dst = %v, want %v", got, want)
	}
}

func TestAppendChunkQuadsAutoCap(t *testing.T) {
	dg := NewDualGrid(6, 4, 16, 2)
	dg.AddMaterial(Material{Texture: solidTexture(16)})
	wall := Material{Texture: solidTexture(16), AutoCap: true}
	dg.AddMaterial(wall)
	dg.SetCell(0, 2, 1)
	quads := dg.AppendChunkQuads(nil, image.Pt(0, 0))
	foundNorthCap := false
	for _, quad := range quads {
		if quad.Layer == 1 && image.Pt(16, 16).In(quad.Dst) {
			foundNorthCap = true
		}
	}
	if !foundNorthCap {
		t.Fatal("AutoCap north cap quad did not cover the extended cell")
	}
}

func TestAppendDebugRects(t *testing.T) {
	dg := NewDualGrid(1, 1, 16, 0)
	rects := dg.AppendDebugRects(nil, image.Rect(0, 0, 514, 514))
	if len(rects) != 2 {
		t.Fatalf("debug rect count = %d, want 2", len(rects))
	}
	if want := (DebugRect{Rect: image.Rect(8, 8, 24, 24), Color: DebugMaterialColor(0)}); rects[0] != want {
		t.Fatalf("cell debug rect = %+v, want %+v", rects[0], want)
	}
	if want := (DebugRect{Rect: image.Rect(0, 0, 512, 512), Color: DebugChunkBorderColor}); rects[1] != want {
		t.Fatalf("chunk debug rect = %+v, want %+v", rects[1], want)
	}
	if got := dg.AppendDebugRects(nil, image.Rectangle{}); len(got) != 0 {
		t.Fatalf("empty debug view returned %d rects", len(got))
	}

	large := NewDualGrid(512, 512, 16, 0)
	worldSize := 512 * 16
	largeRects := large.AppendDebugRects(nil, image.Rect(0, 0, worldSize, worldSize))
	if len(largeRects) == 0 {
		t.Fatal("large debug view returned no chunk borders")
	}
	materialColor := DebugMaterialColor(0)
	for _, rect := range largeRects {
		if rect.Color == materialColor {
			t.Fatal("large debug view included cell borders")
		}
		if rect.Color != DebugChunkBorderColor {
			t.Fatalf("unexpected debug color %v", rect.Color)
		}
		if rect.Rect.Dx() != 32*16 || rect.Rect.Dy() != 32*16 {
			t.Fatalf("debug chunk rect = %v, want 512x512", rect.Rect)
		}
	}
}
