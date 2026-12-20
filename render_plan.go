package dualgrid

import "image"

const (
	chunkTileCount = 32
	chunkMargin    = 1
	// A chunk can contain at most one canonical tile per dual cell plus one
	// overlay cell per logical cell, including the cell before the chunk origin.
	maxTilesPerChunk = (chunkTileCount + 1) * (chunkTileCount + 1)
)

// Quad describes one axis-aligned tile sprite in world pixels.
type Quad struct {
	Layer   TileType
	Texture *image.RGBA
	Src     image.Rectangle
	Dst     image.Rectangle
}

// WorldBounds returns the rendered world rectangle in world pixels.
func (dg *DualGrid) WorldBounds() image.Rectangle {
	return image.Rect(
		0,
		0,
		(dg.WorldGrid.Width+1)*dg.TileSize,
		(dg.WorldGrid.Height+1)*dg.TileSize,
	)
}

func (dg *DualGrid) normalizeLayers() {
	for i := range dg.Layers {
		dg.Layers[i].normalize(dg.TileSize)
	}
}

func (dg *DualGrid) maxMaterialOverhangs() (top, bottom int) {
	for i := range dg.Layers {
		materialTop, materialBottom := dg.Layers[i].overhangs(dg.TileSize)
		top = max(top, materialTop)
		bottom = max(bottom, materialBottom)
	}
	return top, bottom
}

func (dg *DualGrid) chunkRangeForView(
	view image.Rectangle,
	overhangTop, overhangBottom int,
) (minPos, maxPos image.Point, ok bool) {
	if view.Empty() || dg.TileSize <= 0 || dg.WorldGrid.Width < 0 || dg.WorldGrid.Height < 0 {
		return image.Point{}, image.Point{}, false
	}
	chunkPixels := chunkTileCount * dg.TileSize
	worldMaxChunkX := dg.WorldGrid.Width / chunkTileCount
	worldMaxChunkY := dg.WorldGrid.Height / chunkTileCount
	minX := floorDiv(view.Min.X, chunkPixels) - chunkMargin
	minY := floorDiv(view.Min.Y-overhangBottom, chunkPixels) - chunkMargin
	maxX := floorDiv(view.Max.X-1, chunkPixels) + chunkMargin
	maxY := floorDiv(view.Max.Y-1+overhangTop, chunkPixels) + chunkMargin
	if maxX < 0 || maxY < 0 || minX > worldMaxChunkX || minY > worldMaxChunkY {
		return image.Point{}, image.Point{}, false
	}
	minX = max(minX, 0)
	minY = max(minY, 0)
	maxX = min(maxX, worldMaxChunkX)
	maxY = min(maxY, worldMaxChunkY)
	return image.Pt(minX, minY), image.Pt(maxX, maxY), true
}

// ChunkRange returns the inclusive range of chunks intersecting worldView,
// including the chunk margin and material overhang. ok is false when no
// chunks are visible.
func (dg *DualGrid) ChunkRange(worldView image.Rectangle) (min, max image.Point, ok bool) {
	dg.normalizeLayers()
	overhangTop, overhangBottom := dg.maxMaterialOverhangs()
	return dg.chunkRangeForView(worldView, overhangTop, overhangBottom)
}

// ChunkBounds returns a chunk's world-pixel bounds, including top and bottom
// material overhang.
func (dg *DualGrid) ChunkBounds(pos image.Point) image.Rectangle {
	dg.normalizeLayers()
	overhangTop, overhangBottom := dg.maxMaterialOverhangs()
	chunkPixels := chunkTileCount * dg.TileSize
	return image.Rect(
		pos.X*chunkPixels,
		pos.Y*chunkPixels-overhangTop,
		(pos.X+1)*chunkPixels,
		(pos.Y+1)*chunkPixels+overhangBottom,
	)
}

// AppendChunkQuads appends the tile quads for a chunk in layer order. Dst is
// in world pixels; adapters subtract ChunkBounds(pos).Min for chunk-local
// render targets. Quads are clipped by the adapter at chunk or world bounds.
func (dg *DualGrid) AppendChunkQuads(dst []Quad, pos image.Point) []Quad {
	dg.normalizeLayers()
	ts := dg.TileSize
	if ts <= 0 {
		return dst
	}
	chunkPixels := chunkTileCount * ts
	left := pos.X * chunkPixels
	top := pos.Y * chunkPixels
	tileStartX := left / ts
	tileStartY := top / ts
	gridW := dg.WorldGrid.Width
	gridH := dg.WorldGrid.Height

	cellW := chunkTileCount + 1
	cellH := chunkTileCount + 1
	var cells [maxTilesPerChunk]TileType
	chunkCellsInsideGrid := tileStartX >= 1 &&
		tileStartY >= 1 &&
		tileStartX+chunkTileCount <= gridW &&
		tileStartY+chunkTileCount <= gridH
	if chunkCellsInsideGrid {
		cellsData := dg.WorldGrid.Cells
		for cy := range cellH {
			row := cy * cellW
			index := (tileStartX-1)*gridH + tileStartY + cy - 1
			for cx := range cellW {
				cells[row+cx] = cellsData[index]
				index += gridH
			}
		}
	} else {
		for cy := range cellH {
			worldY := tileStartY + cy - 1
			row := cy * cellW
			for cx := range cellW {
				cells[row+cx] = dg.cellOrDefault(tileStartX+cx-1, worldY)
			}
		}
	}

	minTileX := max(0, -tileStartX)
	maxTileX := min(chunkTileCount, gridW+1-tileStartX)
	minTileY := max(0, -tileStartY)
	maxTileY := min(chunkTileCount, gridH+1-tileStartY)
	halfTile := ts / 2

	for i := range dg.Layers {
		mat := &dg.Layers[i]
		if mat.Texture == nil {
			continue
		}
		matType := TileType(i)
		if mat.CellOverlay {
			minCellX := tileStartX - 1
			maxCellX := tileStartX + chunkTileCount - 1
			minCellY := tileStartY - 1
			maxCellY := tileStartY + chunkTileCount - 1
			if matType != dg.DefaultMaterial {
				minCellX = max(0, minCellX)
				maxCellX = min(gridW-1, maxCellX)
				minCellY = max(0, minCellY)
				maxCellY = min(gridH-1, maxCellY)
			}
			for cellY := minCellY; cellY <= maxCellY; cellY++ {
				row := (cellY - tileStartY + 1) * cellW
				for cellX := minCellX; cellX <= maxCellX; cellX++ {
					cellType := cells[row+cellX-tileStartX+1]
					for lowerLayer := 0; lowerLayer < i; lowerLayer++ {
						if dg.Layers[lowerLayer].AutoCap {
							cellType = dg.autoCapCell(cellX, cellY, cellType, TileType(lowerLayer))
						}
					}
					if cellType != matType {
						continue
					}
					tileIndex := mat.tileIndex(MaskFull, cellX, cellY)
					dst = appendQuad(
						dst,
						matType,
						mat,
						tileIndex,
						(cellX+1)*ts+halfTile-mat.OriginX,
						(cellY+1)*ts+ts-mat.OriginY,
					)
				}
			}
			continue
		}

		for y := minTileY; y < maxTileY; y++ {
			tileY := tileStartY + y
			row := y * cellW
			nextRow := row + cellW
			for x := minTileX; x < maxTileX; x++ {
				tileX := tileStartX + x
				tl := cells[row+x]
				tr := cells[row+x+1]
				bl := cells[nextRow+x]
				br := cells[nextRow+x+1]

				maskTL, maskTR, maskBL, maskBR := tl, tr, bl, br
				if mat.AutoCap {
					maskTL = dg.autoCapCell(tileX-1, tileY-1, tl, matType)
					maskTR = dg.autoCapCell(tileX, tileY-1, tr, matType)
					maskBL = dg.autoCapCell(tileX-1, tileY, bl, matType)
					maskBR = dg.autoCapCell(tileX, tileY, br, matType)
					if maskTL != matType && maskTR != matType &&
						maskBL != matType && maskBR != matType {
						continue
					}
				} else if tl != matType && tr != matType &&
					bl != matType && br != matType {
					continue
				}

				var bitmask Shape
				if maskTL >= matType {
					bitmask |= 1 << 3
				}
				if maskTR >= matType {
					bitmask |= 1 << 2
				}
				if maskBL >= matType {
					bitmask |= 1 << 1
				}
				if maskBR >= matType {
					bitmask |= 1 << 0
				}
				tileIndex := mat.tileIndex(bitmask, tileX, tileY)
				dst = appendQuad(
					dst,
					matType,
					mat,
					tileIndex,
					tileX*ts+halfTile-mat.OriginX,
					tileY*ts+ts-mat.OriginY,
				)
			}
		}
	}
	return dst
}

func appendQuad(dst []Quad, layer TileType, mat *Material, tileIndex, dstX, dstY int) []Quad {
	// Build rectangles directly instead of calling image.Rect; this is on the
	// dirty-chunk planning hot path.
	w, h := mat.Width, mat.Height
	srcX := tileIndex * w
	return append(dst, Quad{
		Layer:   layer,
		Texture: mat.Texture,
		Src: image.Rectangle{
			Min: image.Point{X: srcX},
			Max: image.Point{X: srcX + w, Y: h},
		},
		Dst: image.Rectangle{
			Min: image.Point{X: dstX, Y: dstY},
			Max: image.Point{X: dstX + w, Y: dstY + h},
		},
	})
}

func floorDiv(value, divisor int) int {
	quotient := value / divisor
	if value%divisor < 0 {
		quotient--
	}
	return quotient
}

func (m *Material) tileIndex(shape Shape, tileX, tileY int) int {
	variants := m.VariantMap[shape]
	if len(variants) == 0 {
		return int(shape)
	}
	// World-space hashing keeps variants stable as chunks are redrawn.
	tileHash := uint32(tileX)*7919 + uint32(tileY)*6151
	return variants[tileHash%uint32(len(variants))]
}

func (dg *DualGrid) cellOrDefault(x, y int) TileType {
	if x < 0 || y < 0 || x >= dg.WorldGrid.Width || y >= dg.WorldGrid.Height {
		return dg.DefaultMaterial
	}
	return dg.WorldGrid.Cells[x*dg.WorldGrid.Height+y]
}

func (dg *DualGrid) autoCapCell(x, y int, cell, material TileType) TileType {
	if cell != material {
		if cell > material && dg.cellOrDefault(x, y+1) == material {
			return material
		}
		return cell
	}

	north := dg.cellOrDefault(x, y-1)
	south := dg.cellOrDefault(x, y+1)
	if north >= material || south <= material {
		return cell
	}
	west := dg.cellOrDefault(x-1, y)
	east := dg.cellOrDefault(x+1, y)
	if west != material || east != material {
		return cell
	}
	westTwo := dg.cellOrDefault(x-2, y)
	eastTwo := dg.cellOrDefault(x+2, y)
	if westTwo != material && eastTwo != material {
		return south
	}
	return cell
}
