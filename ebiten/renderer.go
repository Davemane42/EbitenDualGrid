// Package ebitenrender provides the Ebiten rendering adapter for the
// engine-neutral dual-grid core. A Renderer owns its Ebiten texture uploads,
// chunk image cache/pool, and vertex buffers; the core DualGrid owns only
// logical state and render-plan versions.
package ebitenrender

import (
	"image"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	"github.com/hajimehoshi/ebiten/v2"
)

type textureEntry struct {
	image      *ebiten.Image
	generation uint64
}

type renderChunk struct {
	image      *ebiten.Image
	version    uint64
	hasContent bool
}

type layoutKey struct {
	tileSize int
	bounds   image.Rectangle
}

// Renderer draws a DualGrid through Ebiten. A renderer is bound to one grid;
// create a new renderer when replacing the grid. It must not outlive its
// Ebiten environment and resources.
type Renderer struct {
	dg *dualgrid.DualGrid

	chunks      map[image.Point]*renderChunk
	chunkPool   []*ebiten.Image
	layout      layoutKey
	layoutValid bool

	textures          map[*image.RGBA]*textureEntry
	textureGeneration uint64
	layerImages       []*ebiten.Image

	vertices    [][]ebiten.Vertex
	quads       []dualgrid.Quad
	quadIndices []uint16
	drawOpts    ebiten.DrawTrianglesOptions

	debugRects []dualgrid.DebugRect
}

// NewRenderer returns a renderer bound to dg. Ebiten resources are created
// lazily on the first draw.
func NewRenderer(dg *dualgrid.DualGrid) *Renderer {
	return &Renderer{
		dg:       dg,
		chunks:   make(map[image.Point]*renderChunk),
		textures: make(map[*image.RGBA]*textureEntry),
	}
}

// Grid returns the grid bound to the renderer.
func (r *Renderer) Grid() *dualgrid.DualGrid {
	if r == nil {
		return nil
	}
	return r.dg
}

// Texture returns the cached Ebiten image for a canonical material texture,
// uploading it if needed. The renderer owns the returned image until Close or
// until it is evicted after the texture leaves the grid's layers.
func (r *Renderer) Texture(texture *image.RGBA) *ebiten.Image {
	if r == nil || texture == nil {
		return nil
	}
	if r.textures == nil {
		r.textures = make(map[*image.RGBA]*textureEntry)
	}
	if entry, ok := r.textures[texture]; ok {
		return entry.image
	}
	entry := &textureEntry{image: ebiten.NewImageFromImage(texture)}
	r.textures[texture] = entry
	return entry.image
}

func (r *Renderer) syncLayout() {
	bounds := r.dg.ChunkBounds(image.Pt(0, 0))
	key := layoutKey{tileSize: r.dg.TileSize, bounds: bounds}
	if r.layoutValid && r.layout == key {
		return
	}
	r.releaseAllChunks()
	r.layout = key
	r.layoutValid = true
	if r.dg.TileSize > 0 {
		chunkTiles := bounds.Dx() / r.dg.TileSize
		maxQuads := (chunkTiles + 1) * (chunkTiles + 1)
		r.ensureQuadIndices(maxQuads)
	}
}

func (r *Renderer) releaseAllChunks() {
	for _, chunk := range r.chunks {
		if chunk.image != nil {
			chunk.image.Deallocate()
		}
	}
	clear(r.chunks)
	for _, chunkImage := range r.chunkPool {
		chunkImage.Deallocate()
	}
	r.chunkPool = r.chunkPool[:0]
}

func (r *Renderer) releaseChunksOutside(min, max image.Point) {
	for pos, chunk := range r.chunks {
		inside := pos.X >= min.X && pos.X <= max.X &&
			pos.Y >= min.Y && pos.Y <= max.Y
		if !inside {
			r.releaseChunk(chunk)
			delete(r.chunks, pos)
		}
	}
}

func (r *Renderer) releaseChunk(chunk *renderChunk) {
	if chunk.image != nil {
		r.chunkPool = append(r.chunkPool, chunk.image)
		chunk.image = nil
	}
	chunk.version = 0
	chunk.hasContent = false
}

func (r *Renderer) acquireChunkImage() (*ebiten.Image, bool) {
	if len(r.chunkPool) == 0 {
		return ebiten.NewImage(r.layout.bounds.Dx(), r.layout.bounds.Dy()), false
	}
	last := len(r.chunkPool) - 1
	chunkImage := r.chunkPool[last]
	r.chunkPool = r.chunkPool[:last]
	return chunkImage, true
}

func (r *Renderer) syncTextures() {
	r.textureGeneration++
	if r.textureGeneration == 0 {
		r.textureGeneration = 1
	}
	if r.textures == nil {
		r.textures = make(map[*image.RGBA]*textureEntry)
	}
	if len(r.layerImages) == len(r.dg.Layers) {
		clear(r.layerImages)
	} else {
		r.layerImages = make([]*ebiten.Image, len(r.dg.Layers))
	}
	for i := range r.dg.Layers {
		texture := r.dg.Layers[i].Texture
		if texture == nil {
			continue
		}
		entry := r.textures[texture]
		if entry == nil {
			entry = &textureEntry{image: ebiten.NewImageFromImage(texture)}
			r.textures[texture] = entry
		}
		entry.generation = r.textureGeneration
		r.layerImages[i] = entry.image
	}
	for texture, entry := range r.textures {
		if entry.generation != r.textureGeneration {
			entry.image.Deallocate()
			delete(r.textures, texture)
		}
	}
}

func (r *Renderer) ensureQuadIndices(count int) {
	if len(r.quadIndices) >= count*6 {
		return
	}
	indices := make([]uint16, count*6)
	for tile := range count {
		base := uint16(tile * 4)
		offset := tile * 6
		indices[offset] = base
		indices[offset+1] = base + 1
		indices[offset+2] = base + 2
		indices[offset+3] = base + 1
		indices[offset+4] = base + 3
		indices[offset+5] = base + 2
	}
	r.quadIndices = indices
}

func (r *Renderer) chunkBounds(pos image.Point) image.Rectangle {
	chunkPixels := r.layout.bounds.Dx()
	return r.layout.bounds.Add(image.Pt(pos.X*chunkPixels, pos.Y*chunkPixels))
}

func (r *Renderer) renderChunk(chunkImage *ebiten.Image, pos image.Point) {
	chunkBounds := r.chunkBounds(pos)
	r.quads = r.dg.AppendChunkQuads(r.quads[:0], pos)
	numLayers := len(r.dg.Layers)
	if len(r.vertices) < numLayers {
		r.vertices = make([][]ebiten.Vertex, numLayers)
	}
	for i := range numLayers {
		r.vertices[i] = r.vertices[i][:0]
	}

	// Iterate by index to avoid copying each Quad value while building vertices.
	for index := range r.quads {
		quad := &r.quads[index]
		if int(quad.Layer) >= numLayers {
			continue
		}
		localDst := quad.Dst.Sub(chunkBounds.Min)
		src := quad.Src
		width := float32(quad.Dst.Dx())
		height := float32(quad.Dst.Dy())
		srcX := float32(src.Min.X)
		srcY := float32(src.Min.Y)
		dstX := float32(localDst.Min.X)
		dstY := float32(localDst.Min.Y)
		verts := append(r.vertices[quad.Layer],
			ebiten.Vertex{
				DstX: dstX, DstY: dstY, SrcX: srcX, SrcY: srcY,
				ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
			},
			ebiten.Vertex{
				DstX: dstX + width, DstY: dstY, SrcX: srcX + width, SrcY: srcY,
				ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
			},
			ebiten.Vertex{
				DstX: dstX, DstY: dstY + height, SrcX: srcX, SrcY: srcY + height,
				ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
			},
			ebiten.Vertex{
				DstX: dstX + width, DstY: dstY + height, SrcX: srcX + width, SrcY: srcY + height,
				ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1,
			},
		)
		r.vertices[quad.Layer] = verts
	}

	for i := range numLayers {
		verts := r.vertices[i]
		if len(verts) == 0 || i >= len(r.layerImages) || r.layerImages[i] == nil {
			continue
		}
		quadCount := len(verts) / 4
		r.ensureQuadIndices(quadCount)
		indices := r.quadIndices[:quadCount*6]
		chunkImage.DrawTriangles(verts, indices, r.layerImages[i], &r.drawOpts)
	}
}

// Draw renders the chunks intersecting worldView plus a one-chunk margin.
// worldView is a world-pixel rectangle before opts transforms it into dst
// coordinates. Drawing is clipped to the rendered world bounds and does not
// clear dst.
func (r *Renderer) Draw(
	dst *ebiten.Image,
	worldView image.Rectangle,
	opts *ebiten.DrawImageOptions,
) {
	if r == nil || r.dg == nil || dst == nil {
		return
	}
	r.syncLayout()
	minChunk, maxChunk, ok := r.dg.ChunkRange(worldView)
	if !ok {
		for pos, chunk := range r.chunks {
			r.releaseChunk(chunk)
			delete(r.chunks, pos)
		}
		return
	}
	r.releaseChunksOutside(minChunk, maxChunk)

	var baseOpts ebiten.DrawImageOptions
	if opts != nil {
		baseOpts = *opts
	}
	worldBounds := r.dg.WorldBounds()
	texturesReady := false
	// Rebuild dirty chunks in a first pass so chunk clears/renders are not
	// interleaved with the large destination DrawImage commands. This preserves
	// chunk caching while avoiding a driver hang when many chunk images are
	// cleared between draws into a large render target.
	for y := minChunk.Y; y <= maxChunk.Y; y++ {
		for x := minChunk.X; x <= maxChunk.X; x++ {
			pos := image.Pt(x, y)
			chunk := r.chunks[pos]
			if chunk == nil {
				chunk = &renderChunk{}
				r.chunks[pos] = chunk
			}
			if chunk.image == nil {
				var reused bool
				chunk.image, reused = r.acquireChunkImage()
				chunk.version = 0
				chunk.hasContent = reused
			}
			version := r.dg.ChunkVersion(pos)
			if chunk.version != version {
				if !texturesReady {
					r.syncTextures()
					texturesReady = true
				}
				if chunk.hasContent {
					chunk.image.Clear()
				}
				r.renderChunk(chunk.image, pos)
				chunk.hasContent = true
				chunk.version = version
			}
		}
	}

	for y := minChunk.Y; y <= maxChunk.Y; y++ {
		for x := minChunk.X; x <= maxChunk.X; x++ {
			pos := image.Pt(x, y)
			chunk := r.chunks[pos]
			chunkBounds := r.chunkBounds(pos)
			drawBounds := chunkBounds.Intersect(worldBounds)
			if drawBounds.Empty() {
				continue
			}
			source := chunk.image
			if drawBounds != chunkBounds {
				sourceBounds := drawBounds.Sub(chunkBounds.Min).Add(chunk.image.Bounds().Min)
				source = chunk.image.SubImage(sourceBounds).(*ebiten.Image)
			}
			chunkOpts := baseOpts
			chunkOpts.GeoM.Reset()
			chunkOpts.GeoM.Translate(
				float64(drawBounds.Min.X),
				float64(drawBounds.Min.Y),
			)
			chunkOpts.GeoM.Concat(baseOpts.GeoM)
			dst.DrawImage(source, &chunkOpts)
		}
	}
}

// DrawDebug draws logical cell borders and chunk borders over an existing
// render using the same world coordinates and camera transform as Draw. It
// preserves the >16,384-cell threshold for omitting individual cell borders and
// does not modify the chunk cache.
func (r *Renderer) DrawDebug(
	dst *ebiten.Image,
	worldView image.Rectangle,
	opts *ebiten.DrawImageOptions,
) {
	if r == nil || r.dg == nil || dst == nil {
		return
	}
	r.debugRects = r.dg.AppendDebugRects(r.debugRects[:0], worldView)
	var geoM ebiten.GeoM
	if opts != nil {
		geoM = opts.GeoM
	}
	for _, debugRect := range r.debugRects {
		strokeDebugRect(dst, geoM, debugRect)
	}
}

// Close deallocates the renderer's chunk and texture images and clears its
// caches. The renderer may be used again afterwards, lazily reallocating
// resources.
func (r *Renderer) Close() {
	if r == nil {
		return
	}
	r.releaseAllChunks()
	for _, entry := range r.textures {
		entry.image.Deallocate()
	}
	clear(r.textures)
	clear(r.layerImages)
	r.layerImages = nil
	r.textures = nil
	r.layoutValid = false
	r.textureGeneration = 0
	r.vertices = nil
	r.quads = nil
	r.quadIndices = nil
	r.debugRects = nil
}
