package dualgrid

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseShapeNames(t *testing.T) {
	names := [16]string{
		"none",
		"outer_br",
		"outer_bl",
		"bottom_edge",
		"outer_tr",
		"right_edge",
		"diagonal_bl_tr",
		"inner_br",
		"outer_tl",
		"diagonal_tl_br",
		"left_edge",
		"inner_bl",
		"top_edge",
		"inner_tr",
		"inner_tl",
		"full",
	}
	for index, name := range names {
		shape, ok := ParseShape(name)
		if !ok || shape != Shape(index) {
			t.Fatalf("ParseShape(%q) = (%v, %t), want (%v, true)", name, shape, ok, Shape(index))
		}
		if got := shape.String(); got != name {
			t.Fatalf("Shape(%d).String() = %q, want %q", index, got, name)
		}
	}
	if _, ok := ParseShape("not_a_shape"); ok {
		t.Fatal("ParseShape accepted an invalid name")
	}
	if _, ok := ParseShape("Shape(16)"); ok {
		t.Fatal("ParseShape accepted an invalid shape string")
	}
}

func TestBuildSidecarFromVariants(t *testing.T) {
	sidecar, err := BuildSidecarFromVariants(
		"assets/material.png",
		16,
		16,
		16,
		8,
		16,
		[]SidecarVariant{
			{Shape: "full", Col: 2, Row: 5},
			{Shape: "none", Col: 1, Row: 4},
			{Name: "  Moss  ", Shape: "outer_bl", Col: 0, Row: 4},
			{Shape: "right_edge", Col: 1, Row: 4},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	wantVariants := []SidecarVariant{
		{Name: "Moss", Shape: "outer_bl", Col: 0, Row: 4},
		{Shape: "right_edge", Col: 1, Row: 4},
		{Shape: "full", Col: 2, Row: 5},
	}
	if sidecar.Version != SidecarVersion || sidecar.Image != "material.png" {
		t.Fatalf("sidecar header = %+v", sidecar)
	}
	if sidecar.TileSize != 16 || sidecar.CellWidth != 16 || sidecar.CellHeight != 16 ||
		sidecar.OriginX != 8 || sidecar.OriginY != 16 {
		t.Fatalf("sidecar geometry = %+v", sidecar)
	}
	if len(sidecar.Variants) != len(wantVariants) {
		t.Fatalf("variants = %+v, want %+v", sidecar.Variants, wantVariants)
	}
	for index := range wantVariants {
		if sidecar.Variants[index] != wantVariants[index] {
			t.Fatalf("variant %d = %+v, want %+v", index, sidecar.Variants[index], wantVariants[index])
		}
	}
	data, err := EncodeSidecar(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasSuffix(data, []byte("\n")) {
		t.Fatal("EncodeSidecar unexpectedly has a trailing newline")
	}
	if !strings.Contains(string(data), `"name": "Moss"`) || strings.Contains(string(data), `"name": ""`) {
		t.Fatalf("encoded sidecar names = %s", data)
	}

	if _, err := BuildSidecarFromVariants("out.png", 16, 16, 16, 8, 16, []SidecarVariant{
		{Shape: "not_a_shape", Col: 0, Row: 4},
	}); err == nil {
		t.Fatal("invalid shape accepted")
	}
	if _, err := BuildSidecarFromVariants("out.png", 16, 16, 16, 8, 16, []SidecarVariant{
		{Shape: "full", Col: 4, Row: 4},
	}); err == nil {
		t.Fatal("invalid column accepted")
	}
	if _, err := BuildSidecarFromVariants("out.png", 16, 16, 16, 8, 16, []SidecarVariant{
		{Shape: "full", Col: 0, Row: 3},
	}); err == nil {
		t.Fatal("invalid row accepted")
	}
	if _, err := BuildSidecarFromVariants("out.png", 16, 16, 16, 8, 16, []SidecarVariant{
		{Shape: "full", Col: 0, Row: 4},
		{Shape: "outer_bl", Col: 0, Row: 4},
	}); err == nil {
		t.Fatal("duplicate variant accepted")
	}
	if _, err := BuildSidecarFromVariants("out.png", 16, 16, 0, 8, 16, nil); err == nil {
		t.Fatal("zero cell height accepted")
	}
}

func TestBuildSidecarFromSheet(t *testing.T) {
	sidecar, err := BuildSidecarFromSheet("out.png", 16, 16, 16, 8, 16, image.NewNRGBA(image.Rect(0, 0, 64, 96)))
	if err != nil {
		t.Fatal(err)
	}
	if len(sidecar.Variants) != 8 {
		t.Fatalf("variant count = %d, want 8", len(sidecar.Variants))
	}
	want := []SidecarVariant{
		{Shape: "outer_bl", Col: 0, Row: 4},
		{Shape: "right_edge", Col: 1, Row: 4},
		{Shape: "inner_bl", Col: 2, Row: 4},
		{Shape: "bottom_edge", Col: 3, Row: 4},
		{Shape: "diagonal_tl_br", Col: 0, Row: 5},
		{Shape: "inner_br", Col: 1, Row: 5},
		{Shape: "full", Col: 2, Row: 5},
		{Shape: "inner_tl", Col: 3, Row: 5},
	}
	for index := range want {
		if sidecar.Variants[index] != want[index] {
			t.Fatalf("variant %d = %+v, want %+v", index, sidecar.Variants[index], want[index])
		}
	}
	if sidecar.Image != "out.png" {
		t.Fatalf("image = %q, want out.png", sidecar.Image)
	}
	noVariants, err := BuildSidecarFromSheet("plain.png", 16, 16, 16, 8, 16, image.NewNRGBA(image.Rect(0, 0, 64, 64)))
	if err != nil {
		t.Fatal(err)
	}
	if len(noVariants.Variants) != 0 || noVariants.Variants == nil {
		t.Fatalf("empty variants = %#v, want empty non-nil slice", noVariants.Variants)
	}
	if _, err := BuildSidecarFromSheet("out.png", 16, 16, 16, 8, 16, nil); err == nil {
		t.Fatal("nil sheet accepted")
	}
	if _, err := BuildSidecarFromSheet("out.png", 16, 16, 0, 8, 16, image.NewNRGBA(image.Rect(0, 0, 64, 64))); err == nil {
		t.Fatal("zero cell height accepted")
	}
}

func TestSidecarRoundTripAndMaterial(t *testing.T) {
	const (
		tileSize   = 16
		cellWidth  = 16
		cellHeight = 16
	)
	sheet := image.NewRGBA(image.Rect(0, 0, 4*cellWidth, 6*cellHeight))
	for row := range 6 {
		for col := range 4 {
			c := color.RGBA{
				R: uint8(20 + row*30 + col*5),
				G: uint8(40 + col*20),
				B: uint8(60 + row*10),
				A: 255,
			}
			for y := row * cellHeight; y < (row+1)*cellHeight; y++ {
				for x := col * cellWidth; x < (col+1)*cellWidth; x++ {
					sheet.SetRGBA(x, y, c)
				}
			}
		}
	}
	sidecar, err := BuildSidecarFromSheet("material.png", tileSize, cellWidth, cellHeight, 8, 16, sheet)
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeSidecar(sidecar)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseSidecar(data)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Version != SidecarVersion || len(parsed.Variants) != len(sidecar.Variants) {
		t.Fatalf("parsed sidecar = %+v", parsed)
	}
	path := filepath.Join(t.TempDir(), "material.autotile.json")
	if err := WriteSidecar(path, sidecar); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadSidecar(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Version != sidecar.Version || loaded.Image != sidecar.Image ||
		loaded.TileSize != sidecar.TileSize || loaded.CellWidth != sidecar.CellWidth ||
		loaded.CellHeight != sidecar.CellHeight || loaded.OriginX != sidecar.OriginX ||
		loaded.OriginY != sidecar.OriginY || len(loaded.Variants) != len(sidecar.Variants) {
		t.Fatalf("loaded sidecar = %+v, want %+v", loaded, sidecar)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, data) {
		t.Fatalf("WriteSidecar bytes = %s, want %s", raw, data)
	}

	material, err := NewMaterialFromSidecar(loaded, sheet)
	if err != nil {
		t.Fatal(err)
	}
	if material.Width != cellWidth || material.Height != cellHeight ||
		material.OriginX != 8 || material.OriginY != 16 {
		t.Fatalf("material geometry = %+v", material)
	}
	if material.TileCount != 16+len(loaded.Variants) {
		t.Fatalf("tile count = %d, want %d", material.TileCount, 16+len(loaded.Variants))
	}
	for slot := range 16 {
		col, row := SourceCell(Shape(slot))
		want := sheet.RGBAAt(col*cellWidth, row*cellHeight)
		if got := material.Texture.RGBAAt(slot*cellWidth, 0); got != want {
			t.Fatalf("canonical slot %d = %v, want %v", slot, got, want)
		}
	}
	for index, variant := range loaded.Variants {
		slot := 16 + index
		want := sheet.RGBAAt(variant.Col*cellWidth, variant.Row*cellHeight)
		if got := material.Texture.RGBAAt(slot*cellWidth, 0); got != want {
			t.Fatalf("variant slot %d = %v, want %v", slot, got, want)
		}
	}
	if material.VariantMap[MaskFull][0] != int(MaskFull) {
		t.Fatalf("full VariantMap = %v, want canonical slot first", material.VariantMap[MaskFull])
	}

	if _, err := sidecar.NewMaterial(sheet); err != nil {
		t.Fatalf("Sidecar.NewMaterial: %v", err)
	}
	if _, err := NewMaterialFromSidecar(loaded, image.NewRGBA(image.Rect(0, 0, 32, 64))); !errors.Is(err, ErrTilemapDimension) {
		t.Fatalf("wrong sheet size error = %v, want ErrTilemapDimension", err)
	}
}

func TestSidecarValidationAndLoadErrors(t *testing.T) {
	valid := Sidecar{
		Version:    SidecarVersion,
		Image:      "material.png",
		TileSize:   16,
		CellWidth:  16,
		CellHeight: 16,
		OriginX:    8,
		OriginY:    16,
		Variants:   []SidecarVariant{{Shape: "full", Col: 2, Row: 4}},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid sidecar rejected: %v", err)
	}
	invalid := []struct {
		name string
		edit func(*Sidecar)
	}{
		{name: "version", edit: func(s *Sidecar) { s.Version = SidecarVersion + 1 }},
		{name: "tile size", edit: func(s *Sidecar) { s.TileSize = 0 }},
		{name: "cell width", edit: func(s *Sidecar) { s.CellWidth = 0 }},
		{name: "origin", edit: func(s *Sidecar) { s.OriginX = 0 }},
		{name: "shape", edit: func(s *Sidecar) { s.Variants[0].Shape = "bad" }},
		{name: "column", edit: func(s *Sidecar) { s.Variants[0].Col = 4 }},
		{name: "row", edit: func(s *Sidecar) { s.Variants[0].Row = 3 }},
		{name: "duplicate", edit: func(s *Sidecar) {
			s.Variants = append(s.Variants, SidecarVariant{Shape: "outer_bl", Col: 2, Row: 4})
		}},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			sidecar := valid
			sidecar.Variants = append([]SidecarVariant(nil), valid.Variants...)
			tt.edit(&sidecar)
			if err := sidecar.Validate(); err == nil {
				t.Fatal("Validate accepted invalid sidecar")
			}
		})
	}

	if _, err := ParseSidecar([]byte("{")); err == nil {
		t.Fatal("ParseSidecar accepted malformed JSON")
	}
	if _, err := LoadSidecar(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Fatal("LoadSidecar accepted a missing file")
	}
	badVersion := valid
	badVersion.Version = SidecarVersion + 1
	data, err := EncodeSidecar(badVersion)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bad.autotile.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSidecar(path); err == nil {
		t.Fatal("LoadSidecar accepted an invalid version")
	}
}

func TestLoadMaterialFromSidecar(t *testing.T) {
	const (
		cellWidth  = 16
		cellHeight = 16
	)
	dir := t.TempDir()
	sheetPath := filepath.Join(dir, "material.png")
	sidecarPath := filepath.Join(dir, "material.autotile.json")

	sheet := image.NewNRGBA(image.Rect(0, 0, 4*cellWidth, 5*cellHeight))
	for row := range 5 {
		for col := range 4 {
			c := color.NRGBA{
				R: uint8(20 + row*30 + col*5),
				G: uint8(40 + col*20),
				B: uint8(60 + row*10),
				A: 255,
			}
			for y := row * cellHeight; y < (row+1)*cellHeight; y++ {
				for x := col * cellWidth; x < (col+1)*cellWidth; x++ {
					sheet.SetNRGBA(x, y, c)
				}
			}
		}
	}
	file, err := os.Create(sheetPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, sheet); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	sidecar, err := BuildSidecarFromSheet(
		sheetPath,
		16,
		cellWidth,
		cellHeight,
		8,
		16,
		sheet,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteSidecar(sidecarPath, sidecar); err != nil {
		t.Fatal(err)
	}

	material, err := LoadMaterialFromSidecar(sidecarPath, "")
	if err != nil {
		t.Fatalf("LoadMaterialFromSidecar relative sheet: %v", err)
	}
	if material.TileCount != 16+len(sidecar.Variants) {
		t.Fatalf("tile count = %d, want %d", material.TileCount, 16+len(sidecar.Variants))
	}
	if material.Width != cellWidth || material.Height != cellHeight ||
		material.OriginX != 8 || material.OriginY != 16 {
		t.Fatalf("material geometry = %+v", material)
	}
	for slot := range 16 {
		col, row := SourceCell(Shape(slot))
		want := sheet.NRGBAAt(col*cellWidth, row*cellHeight)
		if got := material.Texture.RGBAAt(slot*cellWidth, 0); got != (color.RGBA{
			R: want.R,
			G: want.G,
			B: want.B,
			A: want.A,
		}) {
			t.Fatalf("canonical slot %d pixel mismatch", slot)
		}
	}
	explicit, err := LoadMaterialFromSidecar(sidecarPath, sheetPath)
	if err != nil {
		t.Fatalf("LoadMaterialFromSidecar explicit sheet: %v", err)
	}
	if explicit.TileCount != material.TileCount {
		t.Fatalf("explicit sheet tile count = %d, want %d", explicit.TileCount, material.TileCount)
	}

	if _, err := LoadMaterialFromSidecar(filepath.Join(dir, "missing.json"), ""); err == nil {
		t.Fatal("helper accepted missing sidecar")
	}
	if _, err := LoadMaterialFromSidecar(sidecarPath, filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("helper accepted missing sheet")
	}
	badPNGPath := filepath.Join(dir, "bad.png")
	if err := os.WriteFile(badPNGPath, []byte("not a png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMaterialFromSidecar(sidecarPath, badPNGPath); err == nil {
		t.Fatal("helper accepted invalid PNG sheet")
	}
	emptyImageSidecar := sidecar
	emptyImageSidecar.Image = ""
	emptyImagePath := filepath.Join(dir, "empty-image.autotile.json")
	if err := WriteSidecar(emptyImagePath, emptyImageSidecar); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMaterialFromSidecar(emptyImagePath, ""); err == nil {
		t.Fatal("helper accepted sidecar without image path")
	}
}
