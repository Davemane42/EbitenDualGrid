package main

import (
	"image"
	"image/draw"
	"log"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	assets "github.com/davemane42/EbitenDualGrid/example/internal/assets"
)

type Mode interface {
	GetName() string
	Setup() *dualgrid.DualGrid
}

var modes = []Mode{DungeonMode{}, ForestMode{}, CaveMode{}}

func mustTilemapMaterial(
	name string,
	sheet image.Image,
	variants dualgrid.VariantSource,
	options ...dualgrid.MaterialOption,
) dualgrid.Material {
	material, err := dualgrid.NewMaterialFromTilemap(tileSize, sheet, variants, options...)
	if err != nil {
		log.Fatal(err)
	}
	material.Name = name
	return material
}

func mustMaskMaterial(
	name string,
	texture, mask image.Image,
	variants dualgrid.VariantSource,
) dualgrid.Material {
	material, err := dualgrid.NewMaterialFromMask(tileSize, texture, mask, variants)
	if err != nil {
		log.Fatal(err)
	}
	material.Name = name
	return material
}

func newVoidMaterial(name string) dualgrid.Material {
	texture := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
	draw.Draw(texture, texture.Bounds(), image.NewUniform(voidColor), image.Point{}, draw.Src)
	material := mustMaskMaterial(name, texture, assets.Images["basic-mask"], nil)
	material.CellOverlay = true
	return material
}

func fillRoomLayout(
	dg *dualgrid.DualGrid,
	floorType, surroundType, wallType dualgrid.TileType,
) {
	dg.DefaultMaterial = wallType
	dg.WorldGrid = dualgrid.NewGridWithValue(16, 16, wallType)

	dg.WorldGrid.FillRect(3, 3, 10, 10, surroundType) // main room
	dg.WorldGrid.FillRect(5, 1, 6, 14, surroundType)  // vertical corridor
	dg.WorldGrid.FillRect(1, 5, 14, 6, surroundType)  // horizontal corridor

	dg.WorldGrid.FillRect(4, 4, 8, 8, floorType)  // main room
	dg.WorldGrid.FillRect(6, 2, 4, 12, floorType) // vertical corridor
	dg.WorldGrid.FillRect(2, 6, 12, 4, floorType) // horizontal corridor
}
