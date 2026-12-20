package dualgrid

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/gob"
	"fmt"
	"io"
)

// SerializationVersion is the version written by Marshal and required by
// Unmarshal inside the serialized grid payload.
const SerializationVersion uint8 = 2

const (
	serializationContainerVersion uint8 = 1
	serializationEncodingZlib     uint8 = 1
	serializationHeaderSize             = len(serializationMagic) + 2 + 8
)

var serializationMagic = [4]byte{'D', 'G', 'R', 'D'}

type serializedGrid struct {
	Version         uint8
	TileSize        int
	DefaultMaterial TileType
	MaterialNames   []string
	Grid            Grid
}

func (dg *DualGrid) marshalGob() ([]byte, error) {
	names := make([]string, len(dg.Layers))
	for i := range dg.Layers {
		names[i] = dg.Layers[i].Name
	}
	state := serializedGrid{
		Version:         SerializationVersion,
		TileSize:        dg.TileSize,
		DefaultMaterial: dg.DefaultMaterial,
		MaterialNames:   names,
		Grid:            dg.WorldGrid,
	}
	var gobData bytes.Buffer
	if err := gob.NewEncoder(&gobData).Encode(state); err != nil {
		return nil, fmt.Errorf("encode dual grid: %w", err)
	}
	return gobData.Bytes(), nil
}

// Marshal encodes the grid dimensions, cells, and material names. The
// serialized version 2 gob payload is wrapped in a zlib-compressed container.
func (dg *DualGrid) Marshal() ([]byte, error) {
	gobData, err := dg.marshalGob()
	if err != nil {
		return nil, err
	}
	return compressSerializedGrid(gobData)
}

// MarshalUncompressed encodes the legacy uncompressed version 2 gob payload
// without the compressed container. It is useful for debugging and inspection;
// Unmarshal accepts both formats.
func (dg *DualGrid) MarshalUncompressed() ([]byte, error) {
	return dg.marshalGob()
}

func compressSerializedGrid(gobData []byte) ([]byte, error) {
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		return nil, fmt.Errorf("create grid compressor: %w", err)
	}
	if _, err := writer.Write(gobData); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("compress dual grid: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("compress dual grid: %w", err)
	}

	out := make([]byte, serializationHeaderSize+compressed.Len())
	copy(out, serializationMagic[:])
	out[len(serializationMagic)] = serializationContainerVersion
	out[len(serializationMagic)+1] = serializationEncodingZlib
	binary.BigEndian.PutUint64(
		out[len(serializationMagic)+2:serializationHeaderSize],
		uint64(len(gobData)),
	)
	copy(out[serializationHeaderSize:], compressed.Bytes())
	return out, nil
}

func hasSerializationMagic(data []byte) bool {
	return len(data) >= len(serializationMagic) &&
		bytes.Equal(data[:len(serializationMagic)], serializationMagic[:])
}

func decompressSerializedGrid(data []byte) ([]byte, error) {
	if len(data) < serializationHeaderSize {
		return nil, fmt.Errorf("truncated compressed dual grid header")
	}
	version := data[len(serializationMagic)]
	if version != serializationContainerVersion {
		return nil, fmt.Errorf(
			"unsupported compression container version %d (want %d)",
			version,
			serializationContainerVersion,
		)
	}
	encoding := data[len(serializationMagic)+1]
	if encoding != serializationEncodingZlib {
		return nil, fmt.Errorf(
			"unsupported compression encoding %d (want %d)",
			encoding,
			serializationEncodingZlib,
		)
	}
	rawLen := binary.BigEndian.Uint64(
		data[len(serializationMagic)+2 : serializationHeaderSize],
	)
	const maxInt64 = int64(^uint64(0) >> 1)
	if rawLen > uint64(maxInt64-1) {
		return nil, fmt.Errorf("compressed dual grid length %d is too large", rawLen)
	}

	reader, err := zlib.NewReader(bytes.NewReader(data[serializationHeaderSize:]))
	if err != nil {
		return nil, fmt.Errorf("decode compressed dual grid: %w", err)
	}
	payload, readErr := io.ReadAll(io.LimitReader(reader, int64(rawLen)+1))
	closeErr := reader.Close()
	if readErr != nil {
		return nil, fmt.Errorf("decode compressed dual grid: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("decode compressed dual grid: %w", closeErr)
	}
	if uint64(len(payload)) != rawLen {
		return nil, fmt.Errorf(
			"invalid compressed dual grid length %d (want %d)",
			len(payload),
			rawLen,
		)
	}
	return payload, nil
}

// Unmarshal decodes data produced by Marshal, including legacy uncompressed
// version 2 gob payloads. Material layers are restored with names but without
// textures, which callers can restore by name.
func Unmarshal(data []byte) (*DualGrid, error) {
	if hasSerializationMagic(data) {
		payload, err := decompressSerializedGrid(data)
		if err != nil {
			return nil, err
		}
		data = payload
	}

	var state serializedGrid
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&state); err != nil {
		return nil, fmt.Errorf("decode dual grid: %w", err)
	}
	if state.Version != SerializationVersion {
		return nil, fmt.Errorf("unsupported serialization version %d (want %d)", state.Version, SerializationVersion)
	}
	if !hasValidCellCount(state.Grid) {
		return nil, fmt.Errorf(
			"invalid grid dimensions %dx%d for %d cells",
			state.Grid.Width,
			state.Grid.Height,
			len(state.Grid.Cells),
		)
	}

	dg := NewDualGrid(
		state.Grid.Width,
		state.Grid.Height,
		state.TileSize,
		state.DefaultMaterial,
	)
	copy(dg.WorldGrid.Cells, state.Grid.Cells)
	dg.Layers = make([]Material, len(state.MaterialNames))
	dg.materialNames = make(map[string]TileType, len(state.MaterialNames))
	for i, name := range state.MaterialNames {
		dg.Layers[i].Name = name
		if name != "" {
			dg.materialNames[name] = TileType(i)
		}
	}
	return dg, nil
}

func hasValidCellCount(grid Grid) bool {
	if grid.Width < 0 || grid.Height < 0 {
		return false
	}
	if grid.Width == 0 || grid.Height == 0 {
		return len(grid.Cells) == 0
	}
	// Division checks width*height without overflowing int.
	return len(grid.Cells)%grid.Width == 0 && len(grid.Cells)/grid.Width == grid.Height
}
