package main

import (
	"image/color"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	assets "github.com/davemane42/EbitenDualGrid/example/internal/assets"
)

const (
	caveRockMaterialName     = "cave-rock"
	caveDirtMaterialName     = "cave-dirt"
	caveRockWallMaterialName = "cave-rock-wall"
	caveVoidMaterialName     = "cave-void"
)

type CaveMode struct{}

func (CaveMode) GetName() string { return "Cave" }

func (CaveMode) Setup() *dualgrid.DualGrid {
	mats := assets.TileStrip("materialTypes", tileSize)
	rockMat := mustMaskMaterial(caveRockMaterialName, mats[0], assets.Images["rockMask"], nil)
	dirtMat := mustMaskMaterial(caveDirtMaterialName, mats[1], assets.Images["rockMask"], nil)
	wallMat := mustTilemapMaterial(
		caveRockWallMaterialName,
		assets.Images["rockTallWall3"],
		dualgrid.VariantRows{
			4: {dualgrid.TopEdge, dualgrid.TopEdge, dualgrid.TopEdge, dualgrid.TopEdge},
		},
		dualgrid.WithCellSize(tileSize, 3*tileSize),
	)
	wallMat.AutoCap = true
	voidMat := newVoidMaterial(caveVoidMaterialName)

	dg := dualgrid.NewDualGrid(16, 16, tileSize, 0)
	rockType := dg.AddMaterial(rockMat)
	dirtType := dg.AddMaterial(dirtMat)
	wallType := dg.AddMaterial(wallMat)
	dg.AddMaterial(voidMat)
	fillRoomLayout(dg, rockType, dirtType, wallType)

	hotbarPreviewShapes[int(wallType)] = dualgrid.TopEdge
	materialsColors = []color.Color{
		color.RGBA{139, 155, 180, 255}, // Rock
		color.RGBA{115, 62, 57, 255},   // Dirt
		color.RGBA{254, 255, 52, 255},  // Rock Wall
		color.RGBA{254, 174, 52, 255},  // Void
	}
	return dg
}
