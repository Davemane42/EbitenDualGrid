package main

import (
	"image"
	"log"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	assets "github.com/davemane42/EbitenDualGrid/example/assets"
	"github.com/hajimehoshi/ebiten/v2"
)

const (
	tileSize     = 16
	gridWidth    = 20
	gridHeight   = 14
	screenWidth  = (gridWidth + 1) * tileSize
	screenHeight = (gridHeight + 1) * tileSize
)

const (
	MatRock      dualgrid.TileType = 0
	MatDarkRock  dualgrid.TileType = 1
	MatDarkGrass dualgrid.TileType = 2
	MatGrass     dualgrid.TileType = 3
)

type Game struct {
	dualGrid dualgrid.DualGrid
}

func NewGame() *Game {
	dg := dualgrid.NewDualGrid(gridWidth, gridHeight, tileSize, MatGrass)

	mats := make([]*ebiten.Image, assets.Images["materialTypes"].Bounds().Dx()/tileSize)
	for i := range mats {
		mats[i] = assets.Images["materialTypes"].SubImage(
			image.Rect(i*tileSize, 0, i*tileSize+tileSize, tileSize),
		).(*ebiten.Image)
	}

	rockMat, err := dualgrid.NewMaterialFromMask(tileSize, mats[0], assets.Images["rockMask"], dualgrid.VariantMap{})
	if err != nil {
		log.Fatal(err)
	}
	dirtMat, err := dualgrid.NewMaterialFromMask(tileSize, mats[1], assets.Images["rockMask"], dualgrid.VariantMap{})
	if err != nil {
		log.Fatal(err)
	}

	darkGrassMat, err := dualgrid.NewMaterialFromMask(tileSize, mats[2], assets.Images["grassMask"], dualgrid.VariantRows{
		4: {dualgrid.RightEdge, dualgrid.BottomEdge, dualgrid.TopEdge, dualgrid.LeftEdge},
	})
	if err != nil {
		log.Fatal(err)
	}
	grassMat, err := dualgrid.NewMaterialFromMask(tileSize, mats[3], assets.Images["softMask"], dualgrid.VariantMap{})
	if err != nil {
		log.Fatal(err)
	}

	greenGrass, err := dualgrid.NewMaterialFromTilemap(tileSize, assets.Images["grassTilemap"], dualgrid.VariantMap{})
	if err != nil {
		log.Fatal(err)
	}

	dg.AddMaterial(rockMat)
	dg.AddMaterial(dirtMat)
	dg.AddMaterial(darkGrassMat)
	dg.AddMaterial(grassMat)
	dg.AddMaterial(greenGrass)

	// Draw diagonal bands:
	for x := range gridWidth {
		for y := range gridHeight {
			d := x - y
			switch {
			case d >= 1 && d <= 5:
				dg.SetCell(x, y, MatRock)
			case d >= -4 && d <= 10:
				dg.SetCell(x, y, MatDarkRock)
			case d >= -9 && d <= 15:
				dg.SetCell(x, y, MatDarkGrass)
			}
		}
	}

	return &Game{dualGrid: dg}
}

func (g *Game) Update() error { return nil }

func (g *Game) Draw(screen *ebiten.Image) {
	worldView := image.Rect(0, 0, screenWidth, screenHeight)
	g.dualGrid.DrawTo(screen, worldView, nil)
}

func (g *Game) Layout(_, _ int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth*3, screenHeight*3)
	ebiten.SetWindowTitle("DualGrid - simple example")

	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
