package dualgrid

import (
	"image"
	"image/color"
)

const debugMaxCellCount = 128 * 128

// DebugChunkBorderColor is the color used for chunk borders in debug output.
var DebugChunkBorderColor = color.RGBA{R: 0xff, G: 0x00, B: 0x44, A: 0xff}

// DebugRect is one world-pixel debug outline emitted by AppendDebugRects.
type DebugRect struct {
	Rect  image.Rectangle
	Color color.RGBA
}

// DebugMaterialColor returns the deterministic debug color for a material.
func DebugMaterialColor(material TileType) color.RGBA {
	hash := (uint32(material) + 1) * 2654435761
	hash ^= hash >> 16
	return color.RGBA{
		R: 0x80 | uint8(hash),
		G: 0x80 | uint8(hash>>8),
		B: 0x80 | uint8(hash>>16),
		A: 0xff,
	}
}

// AppendDebugRects appends logical cell borders and chunk borders intersecting
// worldView. Cell borders are skipped when the view contains more than 16,384
// cells. The overlay does not modify render versions.
func (dg *DualGrid) AppendDebugRects(dst []DebugRect, worldView image.Rectangle) []DebugRect {
	if worldView.Empty() {
		return dst
	}

	if cells, ok := dg.debugCellRange(worldView); ok &&
		cells.Dx()*cells.Dy() <= debugMaxCellCount {
		ts := dg.TileSize
		halfTile := ts / 2
		for y := cells.Min.Y; y < cells.Max.Y; y++ {
			for x := cells.Min.X; x < cells.Max.X; x++ {
				left := x*ts + halfTile
				top := y*ts + halfTile
				cellColor := DebugMaterialColor(dg.WorldGrid.Cells[x*dg.WorldGrid.Height+y])
				dst = append(dst, DebugRect{
					Rect:  image.Rect(left, top, left+ts, top+ts),
					Color: cellColor,
				})
			}
		}
	}

	overhangTop, overhangBottom := dg.maxMaterialOverhangs()
	minChunk, maxChunk, ok := dg.chunkRangeForView(worldView, overhangTop, overhangBottom)
	if !ok {
		return dst
	}
	chunkPixels := chunkTileCount * dg.TileSize
	for y := minChunk.Y; y <= maxChunk.Y; y++ {
		for x := minChunk.X; x <= maxChunk.X; x++ {
			left := x * chunkPixels
			top := y * chunkPixels
			dst = append(dst, DebugRect{
				Rect:  image.Rect(left, top, left+chunkPixels, top+chunkPixels),
				Color: DebugChunkBorderColor,
			})
		}
	}
	return dst
}

func (dg *DualGrid) debugCellRange(view image.Rectangle) (image.Rectangle, bool) {
	ts := dg.TileSize
	if ts <= 0 {
		return image.Rectangle{}, false
	}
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
