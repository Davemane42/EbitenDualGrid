package main

import (
	"image/color"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	assets "github.com/davemane42/EbitenDualGrid/example/internal/assets"
)

const (
	dungeonFloorMaterialName = "dungeon-floor"
	dungeonRockMaterialName  = "dungeon-rock"
	dungeonWallMaterialName  = "dungeon-wall"
	dungeonVoidMaterialName  = "dungeon-void"
)

type DungeonMode struct{}

func (DungeonMode) GetName() string { return "Dungeon" }

func (DungeonMode) Setup() *dualgrid.DualGrid {
	mats := assets.TileStrip("materialTypes", tileSize)
	floorMat := mustTilemapMaterial(dungeonFloorMaterialName, assets.Images["floor"], nil)
	rockMat := mustMaskMaterial(dungeonRockMaterialName, mats[0], assets.Images["rockMask"], nil)
	wallMat := mustTilemapMaterial(
		dungeonWallMaterialName,
		assets.Images["cryptTallWall1"],
		nil,
		dualgrid.WithCellSize(tileSize, 2*tileSize),
	)
	wallMat.AutoCap = true
	voidMat := newVoidMaterial(dungeonVoidMaterialName)

	dg := dualgrid.NewDualGrid(16, 16, tileSize, 0)
	floorType := dg.AddMaterial(floorMat)
	dg.AddMaterial(rockMat)
	wallType := dg.AddMaterial(wallMat)
	dg.AddMaterial(voidMat)
	fillRoomLayout(dg, floorType, wallType, wallType)

	hotbarPreviewShapes[int(wallType)] = dualgrid.TopEdge
	materialsColors = []color.Color{
		color.RGBA{139, 155, 180, 255}, // Floor
		color.RGBA{115, 62, 57, 255},   // Rock
		color.RGBA{254, 255, 52, 255},  // Wall
		color.RGBA{254, 174, 52, 255},  // Void
	}
	return dg
}
