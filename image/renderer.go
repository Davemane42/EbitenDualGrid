// Package image provides an optional pure-Go *image.RGBA renderer for headless
// previews, golden tests, and exports. It consumes the same core render-plan
// queries as the Ebiten adapter and is intentionally separate from the GPU fast
// path.
package image

import (
	"image"
	"image/draw"

	dualgrid "github.com/davemane42/EbitenDualGrid"
)

type chunk struct {
	image   *image.RGBA
	version uint64
}

type layoutKey struct {
	tileSize int
	bounds   image.Rectangle
}

// Renderer renders a DualGrid into CPU RGBA images while caching chunk images
// by core render version. A renderer is bound to one grid.
type Renderer struct {
	dg          *dualgrid.DualGrid
	chunks      map[image.Point]*chunk
	layout      layoutKey
	layoutValid bool
	quads       []dualgrid.Quad
}

// NewRenderer returns a CPU renderer bound to dg.
func NewRenderer(dg *dualgrid.DualGrid) *Renderer {
	return &Renderer{
		dg:     dg,
		chunks: make(map[image.Point]*chunk),
	}
}

// Grid returns the grid bound to the renderer.
func (r *Renderer) Grid() *dualgrid.DualGrid {
	if r == nil {
		return nil
	}
	return r.dg
}

func (r *Renderer) syncLayout() {
	bounds := r.dg.ChunkBounds(image.Pt(0, 0))
	key := layoutKey{tileSize: r.dg.TileSize, bounds: bounds}
	if r.layoutValid && r.layout == key {
		return
	}
	clear(r.chunks)
	r.layout = key
	r.layoutValid = true
}

func (r *Renderer) chunkBounds(pos image.Point) image.Rectangle {
	chunkPixels := r.layout.bounds.Dx()
	return r.layout.bounds.Add(image.Pt(pos.X*chunkPixels, pos.Y*chunkPixels))
}

func (r *Renderer) renderChunk(c *chunk, pos image.Point) {
	chunkBounds := r.chunkBounds(pos)
	if c.image == nil || c.image.Bounds().Size() != chunkBounds.Size() {
		c.image = image.NewRGBA(image.Rect(0, 0, chunkBounds.Dx(), chunkBounds.Dy()))
	} else {
		clear(c.image.Pix)
	}
	r.quads = r.dg.AppendChunkQuads(r.quads[:0], pos)
	for _, quad := range r.quads {
		if quad.Texture == nil {
			continue
		}
		drawQuad(c.image, chunkBounds.Min, quad)
	}
}

func drawQuad(dst *image.RGBA, origin image.Point, quad dualgrid.Quad) {
	localDst := quad.Dst.Sub(origin)
	dstRect := localDst.Intersect(dst.Bounds())
	if dstRect.Empty() {
		return
	}
	shift := dstRect.Min.Sub(localDst.Min)
	srcStart := quad.Src.Min.Add(shift)
	srcCandidate := image.Rectangle{Min: srcStart, Max: srcStart.Add(dstRect.Size())}
	srcRect := srcCandidate.Intersect(quad.Texture.Bounds())
	if srcRect.Empty() {
		return
	}
	delta := srcRect.Min.Sub(srcCandidate.Min)
	dstRect = image.Rectangle{
		Min: dstRect.Min.Add(delta),
		Max: dstRect.Min.Add(delta).Add(srcRect.Size()),
	}
	draw.Draw(dst, dstRect, quad.Texture, srcRect.Min, draw.Over)
}

// Draw composites cached chunks into dst at 1:1 world-pixel scale without
// clearing dst. World point worldView.Min maps to dst.Bounds().Min. Drawing is
// clipped to dst bounds and the grid's world bounds.
func (r *Renderer) Draw(dst *image.RGBA, worldView image.Rectangle) {
	if r == nil || r.dg == nil || dst == nil || worldView.Empty() {
		return
	}
	r.syncLayout()
	minChunk, maxChunk, ok := r.dg.ChunkRange(worldView)
	if !ok {
		clear(r.chunks)
		return
	}
	for pos := range r.chunks {
		if pos.X < minChunk.X || pos.X > maxChunk.X ||
			pos.Y < minChunk.Y || pos.Y > maxChunk.Y {
			delete(r.chunks, pos)
		}
	}
	dstWorldMax := worldView.Min.Add(dst.Bounds().Size())
	visibleWorld := worldView.Intersect(image.Rectangle{
		Min: worldView.Min,
		Max: dstWorldMax,
	})
	worldBounds := r.dg.WorldBounds()
	dstOrigin := dst.Bounds().Min
	for y := minChunk.Y; y <= maxChunk.Y; y++ {
		for x := minChunk.X; x <= maxChunk.X; x++ {
			pos := image.Pt(x, y)
			c := r.chunks[pos]
			if c == nil {
				c = &chunk{}
				r.chunks[pos] = c
			}
			version := r.dg.ChunkVersion(pos)
			if c.image == nil || c.version != version {
				r.renderChunk(c, pos)
				c.version = version
			}
			chunkBounds := r.chunkBounds(pos)
			visibleBounds := chunkBounds.Intersect(worldBounds).Intersect(visibleWorld)
			if visibleBounds.Empty() {
				continue
			}
			dstMin := visibleBounds.Min.Sub(worldView.Min).Add(dstOrigin)
			dstRect := image.Rectangle{Min: dstMin, Max: dstMin.Add(visibleBounds.Size())}
			srcPoint := visibleBounds.Min.Sub(chunkBounds.Min)
			draw.Draw(dst, dstRect, c.image, srcPoint, draw.Over)
		}
	}
}

// Render returns a new RGBA image covering worldView at 1:1 world-pixel scale.
// The output is clipped to the grid's world bounds and starts transparent.
func (r *Renderer) Render(worldView image.Rectangle) *image.RGBA {
	if worldView.Empty() {
		return image.NewRGBA(image.Rect(0, 0, max(0, worldView.Dx()), max(0, worldView.Dy())))
	}
	out := image.NewRGBA(image.Rect(0, 0, worldView.Dx(), worldView.Dy()))
	r.Draw(out, worldView)
	return out
}

// RenderWorld renders the full rendered world bounds at 1:1 scale.
func (r *Renderer) RenderWorld() *image.RGBA {
	if r == nil || r.dg == nil {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	return r.Render(r.dg.WorldBounds())
}

// Close clears cached chunk images and layout state.
func (r *Renderer) Close() {
	if r == nil {
		return
	}
	clear(r.chunks)
	r.chunks = nil
	r.layoutValid = false
	r.quads = nil
}
