package dualgrid

import (
	"errors"
	"image"
	"image/color"
	"testing"
)

func fillNRGBA(img *image.NRGBA, c color.NRGBA) {
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

func TestMaterialMaskPremultipliedAlpha(t *testing.T) {
	tests := []struct {
		name         string
		textureAlpha uint8
		maskAlpha    uint8
		wantChannel  uint8
	}{
		{name: "opaque texture", textureAlpha: 255, maskAlpha: 128, wantChannel: 128},
		{name: "soft texture", textureAlpha: 128, maskAlpha: 128, wantChannel: 64},
		{name: "fully transparent mask", textureAlpha: 255, maskAlpha: 0, wantChannel: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			texture := image.NewNRGBA(image.Rect(0, 0, 2, 2))
			fillNRGBA(texture, color.NRGBA{R: 255, G: 255, B: 255, A: tt.textureAlpha})
			mask := image.NewNRGBA(image.Rect(0, 0, 8, 8))
			fillNRGBA(mask, color.NRGBA{R: 255, G: 255, B: 255, A: tt.maskAlpha})
			mat, err := NewMaterialFromMask(2, texture, mask, VariantMap{})
			if err != nil {
				t.Fatal(err)
			}
			got := mat.Texture.RGBAAt(0, 0)
			want := color.RGBA{
				R: tt.wantChannel,
				G: tt.wantChannel,
				B: tt.wantChannel,
				A: tt.wantChannel,
			}
			if got != want {
				t.Fatalf("premultiplied mask pixel = %v, want %v", got, want)
			}
		})
	}
}

func TestMaterialStripLayoutAndVariants(t *testing.T) {
	const tile = 2
	sheet := image.NewRGBA(image.Rect(0, 0, 4*tile, 5*tile))
	for row := range 5 {
		for col := range 4 {
			c := color.RGBA{
				R: uint8(20 + row*30 + col*5),
				G: uint8(40 + col*20),
				B: uint8(60 + row*10),
				A: 255,
			}
			rect := image.Rect(col*tile, row*tile, (col+1)*tile, (row+1)*tile)
			for y := rect.Min.Y; y < rect.Max.Y; y++ {
				for x := rect.Min.X; x < rect.Max.X; x++ {
					sheet.SetRGBA(x, y, c)
				}
			}
		}
	}
	variants := Variants{
		{Shape: MaskOuterBR, Col: 1, Row: 4},
		{Shape: MaskFull, Col: 2, Row: 4},
		{Shape: MaskFull, Col: 3, Row: 4},
	}
	mat, err := NewMaterialFromTilemap(tile, sheet, variants)
	if err != nil {
		t.Fatal(err)
	}
	if mat.TileCount != 19 {
		t.Fatalf("tile count = %d, want 19", mat.TileCount)
	}
	if mat.Texture.Bounds() != image.Rect(0, 0, 19*tile, tile) {
		t.Fatalf("texture bounds = %v, want %v", mat.Texture.Bounds(), image.Rect(0, 0, 19*tile, tile))
	}
	for i := range 16 {
		col, row := SourceCell(Shape(i))
		want := sheet.RGBAAt(col*tile, row*tile)
		if got := mat.Texture.RGBAAt(i*tile, 0); got != want {
			t.Fatalf("canonical slot %d = %v, want source cell (%d,%d) %v", i, got, col, row, want)
		}
	}
	wantSlots := map[Shape][]int{
		MaskOuterBR: {int(MaskOuterBR), 16},
		MaskFull:    {int(MaskFull), 17, 18},
	}
	for shape, want := range wantSlots {
		got := mat.VariantMap[shape]
		if len(got) != len(want) {
			t.Fatalf("variant map %v = %v, want %v", shape, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("variant map %v = %v, want %v", shape, got, want)
			}
		}
	}
	checks := []struct {
		slot int
		col  int
		row  int
	}{
		{slot: 16, col: 1, row: 4},
		{slot: 17, col: 2, row: 4},
		{slot: 18, col: 3, row: 4},
	}
	for _, check := range checks {
		want := sheet.RGBAAt(check.col*tile, check.row*tile)
		if got := mat.Texture.RGBAAt(check.slot*tile, 0); got != want {
			t.Fatalf("variant slot %d = %v, want %v", check.slot, got, want)
		}
	}
}

func TestMaterialConstructorValidation(t *testing.T) {
	validSheet := image.NewRGBA(image.Rect(0, 0, 64, 64))
	tallSheet := image.NewRGBA(image.Rect(0, 0, 64, 128))
	validTexture := image.NewRGBA(image.Rect(0, 0, 16, 16))
	validMask := image.NewRGBA(image.Rect(0, 0, 64, 64))
	if _, err := NewMaterialFromTilemap(16, validSheet, nil, WithCellSize(0, 16)); err == nil {
		t.Fatal("WithCellSize(0,16) succeeded")
	}
	if _, err := NewMaterialFromTilemap(16, validSheet, nil, WithOrigin(0, 16)); err == nil {
		t.Fatal("side-overhanging origin succeeded")
	}
	if _, err := NewMaterialFromTilemap(16, validSheet, nil, WithOrigin(8, -1)); err == nil {
		t.Fatal("negative origin Y succeeded")
	}
	if _, err := NewMaterialFromTilemap(16, tallSheet, nil, WithOrigin(8, 8), WithCellSize(16, 32)); err != nil {
		t.Fatalf("WithCellSize after WithOrigin failed: %v", err)
	}
	mat, err := NewMaterialFromTilemap(
		16,
		tallSheet,
		nil,
		WithOrigin(8, 8),
		WithCellSize(16, 32),
		WithOrigin(8, 16),
	)
	if err != nil {
		t.Fatal(err)
	}
	if mat.Width != 16 || mat.Height != 32 || mat.OriginX != 8 || mat.OriginY != 16 {
		t.Fatalf("geometry = %dx%d origin (%d,%d), want 16x32 origin (8,16)", mat.Width, mat.Height, mat.OriginX, mat.OriginY)
	}

	if _, err := NewMaterialFromTilemap(16, nil, nil); !errors.Is(err, ErrTilemapDimension) {
		t.Fatalf("nil tilemap error = %v, want ErrTilemapDimension", err)
	}
	if _, err := NewMaterialFromTilemap(16, image.NewRGBA(image.Rect(0, 0, 32, 64)), nil); !errors.Is(err, ErrTilemapDimension) {
		t.Fatalf("narrow tilemap error = %v, want ErrTilemapDimension", err)
	}
	if _, err := NewMaterialFromTilemap(16, image.NewRGBA(image.Rect(0, 0, 64, 65)), nil); !errors.Is(err, ErrTilemapDimension) {
		t.Fatalf("irregular tilemap error = %v, want ErrTilemapDimension", err)
	}
	if _, err := NewMaterialFromTilemap(16, validSheet, Variants{{Shape: Shape(16), Col: 0, Row: 0}}); err == nil {
		t.Fatal("invalid variant shape succeeded")
	}
	if _, err := NewMaterialFromTilemap(16, validSheet, Variants{{Shape: Full, Col: 0, Row: 4}}); err == nil {
		t.Fatal("out-of-bounds variant row succeeded")
	}
	if _, err := NewMaterialFromTilemap(16, validSheet, Variants{{Shape: Full, Col: 4, Row: 0}}); err == nil {
		t.Fatal("out-of-bounds variant column succeeded")
	}

	if _, err := NewMaterialFromMask(16, nil, validMask, nil); !errors.Is(err, ErrTextureDimension) {
		t.Fatalf("nil texture error = %v, want ErrTextureDimension", err)
	}
	if _, err := NewMaterialFromMask(16, image.NewRGBA(image.Rect(0, 0, 32, 16)), validMask, nil); !errors.Is(err, ErrTextureDimension) {
		t.Fatalf("wrong texture size error = %v, want ErrTextureDimension", err)
	}
	if _, err := NewMaterialFromMask(16, validTexture, nil, nil); !errors.Is(err, ErrMaskDimension) {
		t.Fatalf("nil mask error = %v, want ErrMaskDimension", err)
	}
	if _, err := NewMaterialFromMask(16, validTexture, image.NewRGBA(image.Rect(0, 0, 80, 64)), nil); !errors.Is(err, ErrMaskDimension) {
		t.Fatalf("wrong mask size error = %v, want ErrMaskDimension", err)
	}
}

func TestMaskConstructorHonorsCellSizeAndVariants(t *testing.T) {
	texture := image.NewNRGBA(image.Rect(0, 0, 4, 8))
	fillNRGBA(texture, color.NRGBA{R: 200, G: 100, B: 50, A: 255})
	mask := image.NewNRGBA(image.Rect(0, 0, 16, 40))
	fillNRGBA(mask, color.NRGBA{R: 255, G: 255, B: 255, A: 128})
	mat, err := NewMaterialFromMask(
		4,
		texture,
		mask,
		VariantRows{4: {Full, Full, Full, Full}},
		WithCellSize(4, 8),
	)
	if err != nil {
		t.Fatal(err)
	}
	if mat.TileCount != 20 || len(mat.VariantMap[Full]) != 5 {
		t.Fatalf("tile count=%d full variants=%d, want 20 and 5", mat.TileCount, len(mat.VariantMap[Full]))
	}
	for slot := range mat.TileCount {
		got := mat.Texture.RGBAAt(slot*4, 0)
		want := color.RGBA{R: 100, G: 50, B: 25, A: 128}
		if got != want {
			t.Fatalf("slot %d pixel = %v, want %v", slot, got, want)
		}
	}
}
