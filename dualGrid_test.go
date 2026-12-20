package dualgrid

import (
	"bytes"
	"encoding/gob"
	"image"
	"testing"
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
	grassType, grassOK := dst.GetMaterialType("grass")
	stoneType, stoneOK := dst.GetMaterialType("stone")
	if !grassOK || !stoneOK || grassType != 0 || stoneType != 1 {
		t.Fatalf("material names = (%d,%t), (%d,%t), want (0,true), (1,true)", grassType, grassOK, stoneType, stoneOK)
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

func TestAddMaterialNormalizesAndReplacesByName(t *testing.T) {
	dg := NewDualGrid(2, 2, 16, 0)
	first := dg.AddMaterial(Material{Name: "ground"})
	if first != 0 {
		t.Fatalf("first material index = %d, want 0", first)
	}
	ground := dg.Layers[first]
	if ground.Width != 16 || ground.Height != 16 || ground.OriginX != 8 || ground.OriginY != 16 {
		t.Fatalf(
			"normalized geometry = %dx%d origin (%d,%d), want 16x16 origin (8,16)",
			ground.Width,
			ground.Height,
			ground.OriginX,
			ground.OriginY,
		)
	}
	replacement := dg.AddMaterial(Material{
		Name:    "ground",
		Width:   8,
		Height:  32,
		OriginX: 4,
		OriginY: 16,
	})
	if replacement != first {
		t.Fatalf("replacement index = %d, want %d", replacement, first)
	}
	if len(dg.Layers) != 1 {
		t.Fatalf("layer count = %d, want 1", len(dg.Layers))
	}
	if dg.Layers[first].Height != 32 {
		t.Fatalf("replacement height = %d, want 32", dg.Layers[first].Height)
	}
}

func TestMaterialOverhangs(t *testing.T) {
	tests := []struct {
		name       string
		material   Material
		wantTop    int
		wantBottom int
	}{
		{name: "default geometry", material: Material{}},
		{
			name:     "upward overhang",
			material: Material{Width: 16, Height: 32, OriginX: 8, OriginY: 32},
			wantTop:  16,
		},
		{
			name:       "downward overhang",
			material:   Material{Width: 16, Height: 32, OriginX: 8, OriginY: 16},
			wantBottom: 16,
		},
		{
			name:       "zero origin Y extends downward",
			material:   Material{Width: 16, Height: 32, OriginX: 8, OriginY: 0},
			wantBottom: 32,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			top, bottom := tt.material.overhangs(16)
			if top != tt.wantTop || bottom != tt.wantBottom {
				t.Fatalf("overhangs = (%d,%d), want (%d,%d)", top, bottom, tt.wantTop, tt.wantBottom)
			}
		})
	}
}

func TestAutoCapCell(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*DualGrid)
		point image.Point
		want  TileType
	}{
		{
			name: "extend north cap",
			setup: func(dg *DualGrid) {
				dg.SetCell(1, 2, 1)
			},
			point: image.Pt(1, 1),
			want:  1,
		},
		{
			name: "extend north cap on top boundary",
			setup: func(dg *DualGrid) {
				dg.SetCell(1, 1, 1)
			},
			point: image.Pt(1, 0),
			want:  1,
		},
		{
			name: "trim isolated south segment",
			setup: func(dg *DualGrid) {
				dg.SetCell(0, 1, 0)
				dg.SetCell(1, 1, 0)
				dg.SetCell(2, 1, 0)
				dg.SetCell(3, 1, 0)
				dg.SetCell(1, 2, 1)
				dg.SetCell(2, 2, 1)
				dg.SetCell(3, 2, 1)
			},
			point: image.Pt(2, 2),
			want:  2,
		},
		{
			name: "preserve longer south cap",
			setup: func(dg *DualGrid) {
				for x := 1; x <= 4; x++ {
					dg.SetCell(x, 1, 0)
					dg.SetCell(x, 2, 1)
				}
			},
			point: image.Pt(3, 2),
			want:  1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dg := NewDualGrid(6, 4, 16, 2)
			tt.setup(dg)
			cell := dg.GetCell(tt.point.X, tt.point.Y)
			if got := dg.autoCapCell(tt.point.X, tt.point.Y, cell, 1); got != tt.want {
				t.Fatalf("autoCapCell(%v) = %d, want %d", tt.point, got, tt.want)
			}
		})
	}
}

func TestChunkVersionsTrackDirtyInvalidation(t *testing.T) {
	dg := NewDualGrid(64, 64, 16, 0)
	origin := image.Pt(0, 0)
	neighbor := image.Pt(1, 0)
	initial := dg.ChunkVersion(origin)
	if initial == 0 {
		t.Fatal("initial chunk version is zero")
	}
	if got := dg.ChunkVersion(neighbor); got != initial {
		t.Fatalf("neighbor version = %d, want %d", got, initial)
	}

	dg.SetCell(1, 1, 1)
	if got := dg.ChunkVersion(origin); got != initial {
		t.Fatalf("SetCell changed version to %d, want %d", got, initial)
	}

	dg.MarkRegionDirty(1, 1, 1, 1)
	regionVersion := dg.ChunkVersion(origin)
	if regionVersion == initial {
		t.Fatal("MarkRegionDirty did not change affected chunk version")
	}
	if got := dg.ChunkVersion(neighbor); got != initial {
		t.Fatalf("unaffected chunk version = %d, want %d", got, initial)
	}

	dg.MarkDirty()
	dirtyVersion := dg.ChunkVersion(neighbor)
	if dirtyVersion == initial || dirtyVersion == regionVersion {
		t.Fatalf("MarkDirty version = %d, want new version", dirtyVersion)
	}
	if got := dg.ChunkVersion(origin); got != dirtyVersion {
		t.Fatalf("origin version after MarkDirty = %d, want %d", got, dirtyVersion)
	}

	dg.AddMaterial(Material{})
	addVersion := dg.ChunkVersion(origin)
	if addVersion == dirtyVersion {
		t.Fatal("AddMaterial did not change chunk version")
	}

	beforeNoop := dg.ChunkVersion(origin)
	dg.MarkRegionDirty(0, 0, 0, 1)
	if got := dg.ChunkVersion(origin); got != beforeNoop {
		t.Fatalf("empty MarkRegionDirty changed version to %d, want %d", got, beforeNoop)
	}

	var zero DualGrid
	zeroInitial := zero.ChunkVersion(origin)
	if zeroInitial == 0 {
		t.Fatal("zero-value DualGrid chunk version is zero")
	}
	zero.MarkDirty()
	if got := zero.ChunkVersion(origin); got == zeroInitial {
		t.Fatal("zero-value DualGrid MarkDirty did not change version")
	}
}
