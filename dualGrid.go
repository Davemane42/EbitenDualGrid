package dualgrid

import "image"

// TileType identifies a layer by its index in DualGrid.Layers.
// The value 0 is always the lowest-priority (bottom) layer.
type TileType uint8

// DualGrid stores a logical grid, its material layers, and render-plan dirty
// versions. Rendering caches and resources are owned by adapters.
type DualGrid struct {
	TileSize        int
	DefaultMaterial TileType
	WorldGrid       Grid
	Layers          []Material

	materialNames  map[string]TileType
	versionBase    uint64
	versionCounter uint64
	chunkVersions  map[image.Point]uint64
}

// NewDualGrid returns a grid filled with defaultMaterial, also used for out-of-bounds corners.
func NewDualGrid(width, height, tileSize int, defaultMaterial TileType) *DualGrid {
	return &DualGrid{
		Layers:          []Material{},
		DefaultMaterial: defaultMaterial,
		TileSize:        tileSize,
		WorldGrid:       NewGridWithValue(width, height, defaultMaterial),
		versionBase:     1,
		versionCounter:  1,
		chunkVersions:   make(map[image.Point]uint64),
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

func (dg *DualGrid) ensureVersionState() {
	if dg.versionCounter == 0 {
		dg.versionCounter = 1
		dg.versionBase = 1
	}
}

// ChunkVersion returns the current render version for a chunk. Caches can
// compare this value with the version they last built instead of consuming
// shared dirty state.
func (dg *DualGrid) ChunkVersion(pos image.Point) uint64 {
	dg.ensureVersionState()
	if version, ok := dg.chunkVersions[pos]; ok {
		return version
	}
	return dg.versionBase
}

// MarkDirty invalidates every loaded chunk. Call it after bulk modifications to WorldGrid.
func (dg *DualGrid) MarkDirty() {
	dg.ensureVersionState()
	dg.versionCounter++
	dg.versionBase = dg.versionCounter
	clear(dg.chunkVersions)
}

// MarkRegionDirty invalidates chunks affected by a logical tile region.
// The region expands by one dual tile on the right and bottom for corner overlap.
func (dg *DualGrid) MarkRegionDirty(tileX, tileY, tileW, tileH int) {
	if tileW <= 0 || tileH <= 0 {
		return
	}
	dg.ensureVersionState()
	dg.versionCounter++
	version := dg.versionCounter
	if dg.chunkVersions == nil {
		dg.chunkVersions = make(map[image.Point]uint64)
	}
	minChunkX := floorDiv(tileX, chunkTileCount)
	maxChunkX := floorDiv(tileX+tileW, chunkTileCount)
	minChunkY := floorDiv(tileY, chunkTileCount)
	maxChunkY := floorDiv(tileY+tileH, chunkTileCount)
	for chunkY := minChunkY; chunkY <= maxChunkY; chunkY++ {
		for chunkX := minChunkX; chunkX <= maxChunkX; chunkX++ {
			dg.chunkVersions[image.Pt(chunkX, chunkY)] = version
		}
	}
}

// InBounds reports whether x, y is inside the grid.
func (dg *DualGrid) InBounds(x, y int) bool {
	return x >= 0 && y >= 0 && x < dg.WorldGrid.Width && y < dg.WorldGrid.Height
}

// AddMaterial normalizes m, appends it as a layer, and returns its index. When
// m.Name is non-empty the material name is registered so GetMaterialType and
// GetMaterial can resolve it. Adding a material whose name already exists
// replaces the existing layer's material and returns the existing index.
func (dg *DualGrid) AddMaterial(m Material) TileType {
	m.normalize(dg.TileSize)
	if m.Name != "" {
		if idx, ok := dg.materialNames[m.Name]; ok {
			dg.Layers[idx] = m
			dg.MarkDirty()
			return idx
		}
	}
	idx := TileType(len(dg.Layers))
	if m.Name != "" {
		if dg.materialNames == nil {
			dg.materialNames = make(map[string]TileType)
		}
		dg.materialNames[m.Name] = idx
	}
	dg.Layers = append(dg.Layers, m)
	dg.MarkDirty()
	return idx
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
