package assets

import (
	"image"
	"testing"
)

func TestTileStrip(t *testing.T) {
	const tileSize = 16
	full := Images["materialTypes"]
	want := full.Bounds().Dx() / tileSize
	textures := TileStrip("materialTypes", tileSize)
	if len(textures) != want {
		t.Fatalf("TileStrip length = %d, want %d", len(textures), want)
	}
	for i, texture := range textures {
		wantBounds := image.Rect(i*tileSize, 0, (i+1)*tileSize, tileSize)
		if got := texture.Bounds(); got != wantBounds {
			t.Fatalf("TileStrip[%d] bounds = %v, want %v", i, got, wantBounds)
		}
	}
}
