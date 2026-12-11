package dualgrid

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	chunkTileCount    = 32
	chunkMargin       = 1
	debugMaxCellCount = 128 * 128
)

type chunkPosition struct {
	x int
	y int
}

type renderChunk struct {
	image   *ebiten.Image
	isDirty bool
}

type chunkRange struct {
	minX int
	minY int
	maxX int
	maxY int
}

// DrawTo renders the chunks intersecting worldView, plus a one-chunk margin.
// worldView is a world-pixel rectangle before opts transforms it into dst coordinates.
// DrawTo does not clear dst.
func (dg *DualGrid) DrawTo(dst *ebiten.Image, worldView image.Rectangle, opts *ebiten.DrawImageOptions) {
	dg.prepareChunkCache()
	visible, ok := dg.chunkRangeForView(worldView)
	if !ok {
		for _, chunk := range dg.chunks {
			dg.releaseChunk(chunk)
		}
		return
	}
	dg.releaseChunksOutside(visible)

	var baseOpts ebiten.DrawImageOptions
	if opts != nil {
		baseOpts = *opts
	}
	chunkPixels := chunkTileCount * dg.TileSize
	for y := visible.minY; y <= visible.maxY; y++ {
		for x := visible.minX; x <= visible.maxX; x++ {
			pos := chunkPosition{x: x, y: y}
			chunk := dg.chunks[pos]
			if chunk == nil {
				chunk = &renderChunk{isDirty: true}
				dg.chunks[pos] = chunk
			}
			if chunk.image == nil {
				chunk.image = dg.acquireChunkImage()
				chunk.isDirty = true
			}
			if chunk.isDirty {
				chunk.image.Clear()
				dg.renderTo(chunk.image, x*chunkPixels, y*chunkPixels)
				chunk.isDirty = false
			}

			chunkOpts := baseOpts
			chunkOpts.GeoM.Reset()
			chunkOpts.GeoM.Translate(
				float64(x*chunkPixels),
				float64(y*chunkPixels-dg.chunkOverhang),
			)
			chunkOpts.GeoM.Concat(baseOpts.GeoM)
			dst.DrawImage(chunk.image, &chunkOpts)
		}
	}
}

var debugChunkBorderColor = color.RGBA{R: 0xff, G: 0x00, B: 0x44, A: 0xff}

type debugOverlay struct {
	dst  *ebiten.Image
	geoM ebiten.GeoM
}

// DrawDebugTo draws logical cell borders and chunk borders over an existing render.
// Cell borders are skipped when the view contains more than 16,384 cells.
// It uses the same world coordinates and camera transform as DrawTo and does not
// modify the chunk cache.
func (dg *DualGrid) DrawDebugTo(dst *ebiten.Image, worldView image.Rectangle, opts *ebiten.DrawImageOptions) {
	if worldView.Empty() {
		return
	}
	overlay := debugOverlay{dst: dst}
	if opts != nil {
		overlay.geoM = opts.GeoM
	}

	cells, ok := dg.debugCellRange(worldView)
	if ok && cells.Dx()*cells.Dy() <= debugMaxCellCount {
		ts := dg.TileSize
		halfTile := ts / 2
		for y := cells.Min.Y; y < cells.Max.Y; y++ {
			for x := cells.Min.X; x < cells.Max.X; x++ {
				left := x*ts + halfTile
				top := y*ts + halfTile
				cellColor := debugMaterialColor(dg.WorldGrid.Cells[x*dg.WorldGrid.Height+y])
				overlay.rectangle(image.Rect(left, top, left+ts, top+ts), cellColor)
			}
		}
	}

	chunks, ok := dg.chunkRangeForView(worldView)
	if !ok {
		return
	}
	chunkPixels := chunkTileCount * dg.TileSize
	for y := chunks.minY; y <= chunks.maxY; y++ {
		for x := chunks.minX; x <= chunks.maxX; x++ {
			left := x * chunkPixels
			top := y * chunkPixels
			overlay.rectangle(
				image.Rect(left, top, left+chunkPixels, top+chunkPixels),
				debugChunkBorderColor,
			)
		}
	}
}

func (dg *DualGrid) debugCellRange(view image.Rectangle) (image.Rectangle, bool) {
	ts := dg.TileSize
	halfTile := ts / 2
	minX := max(0, floorDiv(view.Min.X-halfTile, ts))
	minY := max(0, floorDiv(view.Min.Y-halfTile, ts))
	maxX := min(dg.WorldGrid.Width-1, floorDiv(view.Max.X-1-halfTile, ts))
	maxY := min(dg.WorldGrid.Height-1, floorDiv(view.Max.Y-1-halfTile, ts))
	if minX > maxX || minY > maxY {
		return image.Rectangle{}, false
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), true
}

func debugMaterialColor(material TileType) color.RGBA {
	hash := (uint32(material) + 1) * 2654435761
	hash ^= hash >> 16
	return color.RGBA{
		R: 0x80 | uint8(hash),
		G: 0x80 | uint8(hash>>8),
		B: 0x80 | uint8(hash>>16),
		A: 0xff,
	}
}

func (o debugOverlay) rectangle(rect image.Rectangle, c color.Color) {
	x0, y0 := o.geoM.Apply(float64(rect.Min.X), float64(rect.Min.Y))
	x1, y1 := o.geoM.Apply(float64(rect.Max.X), float64(rect.Max.Y))
	left := min(x0, x1) + 1
	top := min(y0, y1) + 1
	width := x1 - x0
	if width < 0 {
		width = -width
	}
	height := y1 - y0
	if height < 0 {
		height = -height
	}
	width--
	height--
	if width <= 0 || height <= 0 {
		return
	}
	vector.StrokeRect(
		o.dst,
		float32(left),
		float32(top),
		float32(width),
		float32(height),
		1,
		c,
		false,
	)
}

func (dg *DualGrid) prepareChunkCache() {
	if dg.chunks == nil {
		dg.chunks = map[chunkPosition]*renderChunk{}
	}
	if dg.chunkPool == nil {
		dg.chunkPool = []*ebiten.Image{}
	}
	overhang := dg.maxMaterialOverhang()
	if dg.chunkTileSize == dg.TileSize && dg.chunkOverhang == overhang {
		return
	}
	for _, chunk := range dg.chunks {
		if chunk.image != nil {
			chunk.image.Deallocate()
			chunk.image = nil
		}
		chunk.isDirty = true
	}
	for _, chunkImage := range dg.chunkPool {
		chunkImage.Deallocate()
	}
	dg.chunkPool = dg.chunkPool[:0]
	dg.chunkTileSize = dg.TileSize
	dg.chunkOverhang = overhang
}

func (dg *DualGrid) maxMaterialOverhang() int {
	var overhang int
	for _, material := range dg.Layers {
		overhang = max(overhang, material.overhang(dg.TileSize))
	}
	return overhang
}

func (dg *DualGrid) chunkRangeForView(view image.Rectangle) (chunkRange, bool) {
	if view.Empty() || dg.WorldGrid.Width < 0 || dg.WorldGrid.Height < 0 {
		return chunkRange{}, false
	}
	chunkPixels := chunkTileCount * dg.TileSize
	worldMaxChunkX := dg.WorldGrid.Width / chunkTileCount
	worldMaxChunkY := dg.WorldGrid.Height / chunkTileCount
	r := chunkRange{
		minX: floorDiv(view.Min.X, chunkPixels) - chunkMargin,
		minY: floorDiv(view.Min.Y, chunkPixels) - chunkMargin,
		maxX: floorDiv(view.Max.X-1, chunkPixels) + chunkMargin,
		maxY: floorDiv(view.Max.Y-1+dg.maxMaterialOverhang(), chunkPixels) + chunkMargin,
	}
	if r.maxX < 0 || r.maxY < 0 || r.minX > worldMaxChunkX || r.minY > worldMaxChunkY {
		return chunkRange{}, false
	}
	r.minX = max(r.minX, 0)
	r.minY = max(r.minY, 0)
	r.maxX = min(r.maxX, worldMaxChunkX)
	r.maxY = min(r.maxY, worldMaxChunkY)
	return r, true
}

func (dg *DualGrid) releaseChunksOutside(visible chunkRange) {
	for pos, chunk := range dg.chunks {
		inside := pos.x >= visible.minX && pos.x <= visible.maxX &&
			pos.y >= visible.minY && pos.y <= visible.maxY
		if !inside {
			dg.releaseChunk(chunk)
		}
	}
}

func (dg *DualGrid) releaseChunk(chunk *renderChunk) {
	if chunk.image != nil {
		dg.chunkPool = append(dg.chunkPool, chunk.image)
		chunk.image = nil
	}
	chunk.isDirty = true
}

func (dg *DualGrid) acquireChunkImage() *ebiten.Image {
	chunkPixels := chunkTileCount * dg.TileSize
	if len(dg.chunkPool) == 0 {
		return ebiten.NewImage(chunkPixels, chunkPixels+dg.chunkOverhang)
	}
	last := len(dg.chunkPool) - 1
	chunkImage := dg.chunkPool[last]
	dg.chunkPool = dg.chunkPool[:last]
	return chunkImage
}

func floorDiv(value, divisor int) int {
	quotient := value / divisor
	if value%divisor < 0 {
		quotient--
	}
	return quotient
}

// renderTo renders one chunk's base dual-grid tiles into img from the given
// top-left world pixel coordinate. Image space above that coordinate is reserved
// for tall material overhang. It does not clear img or use the chunk cache.
func (dg *DualGrid) renderTo(img *ebiten.Image, left, top int) {
	bounds := img.Bounds()
	overhang := dg.maxMaterialOverhang()
	widthInTile := bounds.Dx() / dg.TileSize
	heightInTile := (bounds.Dy() - overhang) / dg.TileSize
	tileStartX := left / dg.TileSize
	tileStartY := top / dg.TileSize
	offsetX := float32(left % dg.TileSize)
	offsetY := float32(top % dg.TileSize)
	originX := float32(bounds.Min.X)
	originY := float32(bounds.Min.Y + overhang)
	ts := float32(dg.TileSize)
	gridW := dg.WorldGrid.Width
	gridH := dg.WorldGrid.Height
	cells := dg.WorldGrid.Cells

	var tileX, tileY int
	var tl, tr, bl, br TileType
	var matType TileType
	var matTypeMask [256]bool // TileType is uint8 so max 256 values, no heap alloc per call
	var bitmask int

	numMats := len(dg.Layers)
	if len(dg.vertices) < numMats {
		dg.vertices = make([][]ebiten.Vertex, numMats)
		dg.indices = make([][]uint16, numMats)
	}
	for i := range numMats {
		dg.vertices[i] = dg.vertices[i][:0]
		dg.indices[i] = dg.indices[i][:0]
	}

	for y := range heightInTile {
		tileY = tileStartY + y
		if tileY < 0 || tileY >= gridH+1 {
			continue
		}
		for x := range widthInTile {
			tileX = tileStartX + x
			if tileX < 0 || tileX >= gridW+1 {
				continue
			}

			tl = dg.DefaultMaterial
			tr = dg.DefaultMaterial
			bl = dg.DefaultMaterial
			br = dg.DefaultMaterial

			if tileX >= 1 && tileY >= 1 {
				tl = cells[(tileX-1)*gridH+(tileY-1)]
			}
			if tileX < gridW && tileY >= 1 {
				tr = cells[tileX*gridH+(tileY-1)]
			}
			if tileX >= 1 && tileY < gridH {
				bl = cells[(tileX-1)*gridH+tileY]
			}
			if tileX < gridW && tileY < gridH {
				br = cells[tileX*gridH+tileY]
			}

			matTypeMask[tl] = true
			matTypeMask[tr] = true
			matTypeMask[bl] = true
			matTypeMask[br] = true

			dstX := float32(x)*ts - offsetX + originX
			dstY := float32(y)*ts - offsetY + originY

			// Higher-index materials also contribute to lower layers' masks.
			for i := range numMats {
				if !matTypeMask[i] {
					continue
				}
				matType = TileType(i)
				mat := dg.Layers[matType].normalized(dg.TileSize)
				bitmask = 0
				if tl >= matType {
					bitmask |= 1 << 3
				}
				if tr >= matType {
					bitmask |= 1 << 2
				}
				if bl >= matType {
					bitmask |= 1 << 1
				}
				if br >= matType {
					bitmask |= 1 << 0
				}

				// World-space hashing keeps variants stable as chunks are redrawn.
				if v := mat.VariantMap[bitmask]; len(v) > 0 {
					tileHash := uint32(tileX)*7919 + uint32(tileY)*6151
					bitmask = v[tileHash%uint32(len(v))]
				}

				w := float32(mat.Width)
				h := float32(mat.Height)
				spriteX := dstX + ts/2 - float32(mat.OriginX)
				spriteY := dstY + ts - float32(mat.OriginY)
				srcX := float32(bitmask) * w
				base := uint16(len(dg.vertices[i]))

				// TL, TR, BL, BR
				dg.vertices[i] = append(dg.vertices[i],
					ebiten.Vertex{
						DstX: spriteX, DstY: spriteY, SrcX: srcX, SrcY: 0,
						ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
					},
					ebiten.Vertex{
						DstX: spriteX + w, DstY: spriteY, SrcX: srcX + w, SrcY: 0,
						ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
					},
					ebiten.Vertex{
						DstX: spriteX, DstY: spriteY + h, SrcX: srcX, SrcY: h,
						ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
					},
					ebiten.Vertex{
						DstX: spriteX + w, DstY: spriteY + h, SrcX: srcX + w, SrcY: h,
						ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
					},
				)
				dg.indices[i] = append(dg.indices[i],
					base, base+1, base+2,
					base+1, base+3, base+2,
				)
			}

			// Reset only the entries that were changed
			matTypeMask[tl] = false
			matTypeMask[tr] = false
			matTypeMask[bl] = false
			matTypeMask[br] = false
		}
	}

	// Draw in chunks of at most 65536 vertices. Ebiten indices are uint16, so a
	// single DrawTriangles call cannot address more than that. The per-material
	// vertex buffers are appended in groups of 4 and base wraps at 65536, which
	// makes the stored indices chunk-relative automatically.
	const maxVerticesPerDraw = 1 << 16
	var drawOpts ebiten.DrawTrianglesOptions
	for i, mat := range dg.Layers {
		if mat.Texture == nil {
			continue
		}
		verts := dg.vertices[i]
		inds := dg.indices[i]
		for start := 0; start < len(verts); start += maxVerticesPerDraw {
			end := min(start+maxVerticesPerDraw, len(verts))
			idxStart := (start / 4) * 6
			idxEnd := idxStart + ((end-start)/4)*6
			img.DrawTriangles(verts[start:end], inds[idxStart:idxEnd], mat.Texture, &drawOpts)
		}
	}
}
