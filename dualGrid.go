package dualgrid

import (
	"bytes"
	"encoding/gob"
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
)

// TileType identifies a layer by its index in DualGrid.Layers.
// The value 0 is always the lowest-priority (bottom) layer.
type TileType uint8

// DualGrid stores a logical grid, its material layers, and the render cache.
type DualGrid struct {
	TileSize        int
	DefaultMaterial TileType
	WorldGrid       Grid
	Layers          []Material
	chunks          map[chunkPosition]*renderChunk
	chunkPool       []*ebiten.Image
	chunkTileSize   int
	chunkOverhang   int
	materialNames   map[string]TileType
	vertices        [][]ebiten.Vertex
	indices         [][]uint16
}

// NewDualGrid returns a grid filled with defaultMaterial, also used for out-of-bounds corners.
func NewDualGrid(width, height, tileSize int, defaultMaterial TileType) DualGrid {
	return DualGrid{
		Layers:          []Material{},
		DefaultMaterial: defaultMaterial,
		TileSize:        tileSize,
		WorldGrid:       NewGridWithValue(width, height, defaultMaterial),
		chunks:          map[chunkPosition]*renderChunk{},
		chunkPool:       []*ebiten.Image{},
		chunkTileSize:   tileSize,
	}
}

// SetCell updates a single cell without invalidating the render cache.
// Call MarkRegionDirty after one or more cell edits.
func (dg *DualGrid) SetCell(x, y int, t TileType) {
	dg.WorldGrid.Cells[x*dg.WorldGrid.Height+y] = t
}

// GetCell returns the TileType at the given cell.
func (dg *DualGrid) GetCell(x, y int) TileType {
	return dg.WorldGrid.Cells[x*dg.WorldGrid.Height+y]
}

// MarkDirty invalidates every loaded chunk. Call it after bulk modifications to WorldGrid.
func (dg *DualGrid) MarkDirty() {
	for _, chunk := range dg.chunks {
		chunk.isDirty = true
	}
}

// MarkRegionDirty invalidates loaded chunks affected by a logical tile region.
// The region expands by one dual tile on the right and bottom for corner overlap.
func (dg *DualGrid) MarkRegionDirty(tileX, tileY, tileW, tileH int) {
	if tileW <= 0 || tileH <= 0 {
		return
	}
	minChunkX := floorDiv(tileX, chunkTileCount)
	maxChunkX := floorDiv(tileX+tileW, chunkTileCount)
	minChunkY := floorDiv(tileY, chunkTileCount)
	maxChunkY := floorDiv(tileY+tileH, chunkTileCount)
	for chunkY := minChunkY; chunkY <= maxChunkY; chunkY++ {
		for chunkX := minChunkX; chunkX <= maxChunkX; chunkX++ {
			pos := chunkPosition{x: chunkX, y: chunkY}
			if chunk := dg.chunks[pos]; chunk != nil {
				chunk.isDirty = true
			}
		}
	}
}

// InBounds reports whether x, y is inside the grid.
func (dg *DualGrid) InBounds(x, y int) bool {
	return x >= 0 && y >= 0 && x < dg.WorldGrid.Width && y < dg.WorldGrid.Height
}

// SerializationVersion is the version written by Marshal and required by Unmarshal.
const SerializationVersion uint8 = 2

type serializedGrid struct {
	Version         uint8
	TileSize        int
	DefaultMaterial TileType
	MaterialNames   []string
	Grid            Grid
}

// Marshal encodes the grid dimensions, cells, and material names.
func (dg *DualGrid) Marshal() ([]byte, error) {
	state := serializedGrid{
		Version:         SerializationVersion,
		TileSize:        dg.TileSize,
		DefaultMaterial: dg.DefaultMaterial,
		MaterialNames:   dg.GetMaterialNames(),
		Grid:            dg.WorldGrid,
	}
	var data bytes.Buffer
	if err := gob.NewEncoder(&data).Encode(state); err != nil {
		return nil, fmt.Errorf("encode dual grid: %w", err)
	}
	return data.Bytes(), nil
}

// Unmarshal decodes data produced by Marshal. Material layers are restored with
// names but without textures, which callers can restore by name.
func Unmarshal(data []byte) (*DualGrid, error) {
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
	return &dg, nil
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

// AddMaterial appends a layer for m and returns its index. When m.Name is
// non-empty the material name is registered so GetMaterialType/HasMaterialName
// can resolve it. Adding a material whose name already exists replaces the
// existing layer's material and returns the existing index.
func (dg *DualGrid) AddMaterial(m Material) TileType {
	m = m.normalized(dg.TileSize)
	if m.Name != "" {
		if idx, ok := dg.materialNames[m.Name]; ok {
			dg.Layers[idx] = m
			dg.MarkDirty()
			return idx
		}
	}
	dg.Layers = append(dg.Layers, m)
	idx := TileType(len(dg.Layers) - 1)
	if m.Name != "" {
		if dg.materialNames == nil {
			dg.materialNames = make(map[string]TileType)
		}
		dg.materialNames[m.Name] = idx
	}
	dg.MarkDirty()
	return idx
}

// HasMaterialName reports whether name identifies a material layer.
func (dg *DualGrid) HasMaterialName(name string) bool {
	_, ok := dg.materialNames[name]
	return ok
}

// GetMaterialType resolves a material name to its layer index.
func (dg *DualGrid) GetMaterialType(name string) (TileType, bool) {
	idx, ok := dg.materialNames[name]
	return idx, ok
}

// GetMaterial returns the material registered under name.
func (dg *DualGrid) GetMaterial(name string) (Material, bool) {
	idx, ok := dg.GetMaterialType(name)
	if !ok {
		return Material{}, false
	}
	return dg.Layers[idx], true
}

// GetMaterialNames returns layer names in rendering order.
func (dg *DualGrid) GetMaterialNames() []string {
	names := make([]string, len(dg.Layers))
	for i, m := range dg.Layers {
		names[i] = m.Name
	}
	return names
}
