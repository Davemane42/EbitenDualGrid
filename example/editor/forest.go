package main

import (
	"image/color"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	assets "github.com/davemane42/EbitenDualGrid/example/internal/assets"
)

const (
	forestRockMaterialName       = "forest-rock"
	forestDirtMaterialName       = "forest-dirt"
	forestDarkGrassMaterialName  = "forest-dark-grass"
	forestGrassMaterialName      = "forest-grass"
	forestGreenGrassMaterialName = "forest-green-grass"
	forestFlatGrassMaterialName  = "forest-flat-grass"
	forestTallGrassMaterialName  = "forest-tall-grass"
)

type ForestMode struct{}

func (ForestMode) GetName() string { return "Forest" }

func (ForestMode) Setup() *dualgrid.DualGrid {
	mats := assets.TileStrip("materialTypes", tileSize)
	dg := dualgrid.NewDualGrid(16, 16, tileSize, 0)

	rockMat := mustMaskMaterial(forestRockMaterialName, mats[0], assets.Images["rockMask"], nil)
	dirtMat := mustMaskMaterial(forestDirtMaterialName, mats[1], assets.Images["rockMask"], nil)
	darkGrassMat := mustMaskMaterial(
		forestDarkGrassMaterialName,
		mats[2],
		assets.Images["grassMask"],
		dualgrid.VariantRows{
			4: {dualgrid.RightEdge, dualgrid.BottomEdge, dualgrid.TopEdge, dualgrid.LeftEdge},
		},
	)
	grassMat := mustMaskMaterial(forestGrassMaterialName, mats[3], assets.Images["softMask"], nil)
	greenGrass := mustTilemapMaterial(forestGreenGrassMaterialName, assets.Images["grassTilemap"], nil)
	grassFlat := mustTilemapMaterial(forestFlatGrassMaterialName, assets.Images["grass_flat"], nil)
	grassTall := mustTilemapMaterial(
		forestTallGrassMaterialName,
		assets.Images["grass_tall"],
		nil,
		dualgrid.WithCellSize(tileSize, 2*tileSize),
	)

	dg.AddMaterial(rockMat)
	dg.AddMaterial(dirtMat)
	dg.AddMaterial(darkGrassMat)
	grassType := dg.AddMaterial(grassMat)
	dg.AddMaterial(greenGrass)
	dg.AddMaterial(grassFlat)
	dg.AddMaterial(grassTall)
	dg.DefaultMaterial = grassType
	dg.WorldGrid = dualgrid.NewGridWithValue(16, 16, grassType)

	materialsColors = []color.Color{
		color.RGBA{139, 155, 180, 255}, // Gray
		color.RGBA{115, 62, 57, 255},   // Brown
		color.RGBA{38, 92, 66, 255},    // Dark Green
		color.RGBA{62, 137, 72, 255},   // Green
		color.RGBA{254, 174, 52, 255},  // Orange
		color.RGBA{106, 190, 48, 255},  // Flat Grass
		color.RGBA{167, 199, 112, 255}, // Tall Grass
	}
	return dg
}
