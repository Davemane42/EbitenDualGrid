package dualgrid

import (
	"bytes"
	"encoding/gob"
	"os"
	"testing"
)

func TestMarshalCompressedContainerRoundTrip(t *testing.T) {
	src := NewDualGrid(4, 3, 16, 1)
	src.AddMaterial(Material{Name: "ground"})
	src.AddMaterial(Material{Name: "wall"})
	for x := range 4 {
		for y := range 3 {
			src.SetCell(x, y, TileType((x+y)%2))
		}
	}

	data, err := src.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !hasSerializationMagic(data) {
		t.Fatalf("Marshal output does not start with serialization magic: %x", data[:min(4, len(data))])
	}
	if int(data[len(serializationMagic)]) != int(serializationContainerVersion) {
		t.Fatalf("container version = %d, want %d", data[len(serializationMagic)], serializationContainerVersion)
	}
	if int(data[len(serializationMagic)+1]) != int(serializationEncodingZlib) {
		t.Fatalf("container encoding = %d, want %d", data[len(serializationMagic)+1], serializationEncodingZlib)
	}
	if len(data) >= serializationHeaderSize+8 && !bytes.Equal(data[serializationHeaderSize:serializationHeaderSize+2], []byte{0x78, 0xda}) {
		// zlib BestCompression normally starts with 0x78 0xda; allow other valid zlib headers.
		t.Logf("zlib header = %x", data[serializationHeaderSize:serializationHeaderSize+2])
	}

	loaded, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.TileSize != src.TileSize || loaded.DefaultMaterial != src.DefaultMaterial {
		t.Fatalf("restored header = tileSize %d default %d", loaded.TileSize, loaded.DefaultMaterial)
	}
	if !equalCells(loaded.WorldGrid.Cells, src.WorldGrid.Cells) {
		t.Fatalf("restored cells = %v, want %v", loaded.WorldGrid.Cells, src.WorldGrid.Cells)
	}
	if loaded.Layers[0].Name != "ground" || loaded.Layers[1].Name != "wall" {
		t.Fatalf("restored layers = %+v", loaded.Layers)
	}
}

func TestMarshalUncompressedRoundTrip(t *testing.T) {
	src := NewDualGrid(3, 2, 16, 1)
	src.AddMaterial(Material{Name: "ground"})
	src.AddMaterial(Material{Name: "wall"})
	src.SetCell(1, 1, 0)

	data, err := src.MarshalUncompressed()
	if err != nil {
		t.Fatal(err)
	}
	if hasSerializationMagic(data) {
		t.Fatalf("MarshalUncompressed output unexpectedly has container magic: %x", data[:len(serializationMagic)])
	}
	loaded, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if !equalCells(loaded.WorldGrid.Cells, src.WorldGrid.Cells) {
		t.Fatalf("uncompressed cells = %v, want %v", loaded.WorldGrid.Cells, src.WorldGrid.Cells)
	}
	if loaded.Layers[0].Name != "ground" || loaded.Layers[1].Name != "wall" {
		t.Fatalf("uncompressed layers = %+v", loaded.Layers)
	}
}

func TestUnmarshalLegacyUncompressedGob(t *testing.T) {
	state := serializedGrid{
		Version:         SerializationVersion,
		TileSize:        16,
		DefaultMaterial: 1,
		MaterialNames:   []string{"ground", "wall"},
		Grid: Grid{
			Width:  2,
			Height: 2,
			Cells:  []TileType{0, 1, 1, 0},
		},
	}
	var data bytes.Buffer
	if err := gob.NewEncoder(&data).Encode(state); err != nil {
		t.Fatal(err)
	}
	if hasSerializationMagic(data.Bytes()) {
		t.Fatal("legacy gob unexpectedly has container magic")
	}
	loaded, err := Unmarshal(data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !equalCells(loaded.WorldGrid.Cells, state.Grid.Cells) {
		t.Fatalf("legacy cells = %v, want %v", loaded.WorldGrid.Cells, state.Grid.Cells)
	}
	if loaded.Layers[0].Name != "ground" || loaded.Layers[1].Name != "wall" {
		t.Fatalf("legacy layers = %+v", loaded.Layers)
	}
}

func TestUnmarshalLegacyDungeonFixture(t *testing.T) {
	data, err := os.ReadFile("example/editor/Dungeon.bin")
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.WorldGrid.Width != 16 || loaded.WorldGrid.Height != 16 {
		t.Fatalf("fixture grid = %dx%d, want 16x16", loaded.WorldGrid.Width, loaded.WorldGrid.Height)
	}
	if len(loaded.Layers) == 0 {
		t.Fatal("fixture restored no layers")
	}
}

func TestUnmarshalRejectsInvalidCompressedContainer(t *testing.T) {
	src := NewDualGrid(2, 2, 16, 0)
	src.AddMaterial(Material{Name: "ground"})
	data, err := src.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < serializationHeaderSize+1 {
		t.Fatalf("compressed output too short: %d", len(data))
	}

	tests := []struct {
		name string
		data []byte
	}{
		{name: "truncated header", data: append([]byte(nil), data[:serializationHeaderSize-1]...)},
		{name: "bad container version", data: func() []byte {
			copyData := append([]byte(nil), data...)
			copyData[len(serializationMagic)]++
			return copyData
		}()},
		{name: "bad encoding", data: func() []byte {
			copyData := append([]byte(nil), data...)
			copyData[len(serializationMagic)+1]++
			return copyData
		}()},
		{name: "declared length mismatch", data: func() []byte {
			copyData := append([]byte(nil), data...)
			copyData[serializationHeaderSize-1]++
			return copyData
		}()},
		{name: "corrupt zlib payload", data: func() []byte {
			copyData := append([]byte(nil), data...)
			copyData[len(copyData)-1] ^= 0xff
			return copyData
		}()},
		{name: "truncated zlib payload", data: append([]byte(nil), data[:len(data)-2]...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Unmarshal(tt.data); err == nil {
				t.Fatal("Unmarshal succeeded, want error")
			}
		})
	}
}

func equalCells(a, b []TileType) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
