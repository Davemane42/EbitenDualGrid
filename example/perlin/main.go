package main

import (
	"image"
	"image/color"
	"image/draw"
	"log"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	ebitenrender "github.com/davemane42/EbitenDualGrid/ebiten"
	assets "github.com/davemane42/EbitenDualGrid/example/internal/assets"
	"github.com/davemane42/EbitenDualGrid/example/internal/camera"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	worldWidth   = 512
	worldHeight  = 512
	tileSize     = 16
	screenWidth  = 960
	screenHeight = 640
	noiseScale   = 48.0
	noiseOctaves = 6
	noiseSeed    = int64(42)
)

const (
	materialWater dualgrid.TileType = iota
	materialSand
	materialGrass
	materialDirt
	materialStone
	materialSnow
)

type biome struct {
	name  string
	color color.RGBA
}

var biomes = []biome{
	{name: "water", color: color.RGBA{R: 35, G: 100, B: 220, A: 255}},
	{name: "sand", color: color.RGBA{R: 230, G: 205, B: 110, A: 255}},
	{name: "grass", color: color.RGBA{R: 65, G: 155, B: 65, A: 255}},
	{name: "dirt", color: color.RGBA{R: 135, G: 85, B: 50, A: 255}},
	{name: "stone", color: color.RGBA{R: 125, G: 125, B: 130, A: 255}},
	{name: "snow", color: color.RGBA{R: 245, G: 245, B: 255, A: 255}},
}

type game struct {
	dualGrid  *dualgrid.DualGrid
	renderer  *ebitenrender.Renderer
	camera    camera.Camera
	showDebug bool
}

func newGame() *game {
	dg := dualgrid.NewDualGrid(worldWidth, worldHeight, tileSize, materialWater)
	addBiomeMaterials(dg)

	noise := newPerlinNoise(noiseSeed)
	for x := range worldWidth {
		for y := range worldHeight {
			dg.SetCell(x, y, materialForHeight(islandHeight(noise, x, y)))
		}
	}
	dg.MarkDirty()

	cam := camera.New(1, screenWidth, screenHeight)
	cam.WASD = true
	cam.ClampToWorld = true
	cam.SetWorldSize(worldWidth*tileSize, worldHeight*tileSize)
	cam.LookAt(float64(worldWidth*tileSize)/2, float64(worldHeight*tileSize)/2)
	return &game{
		dualGrid: dg,
		renderer: ebitenrender.NewRenderer(dg),
		camera:   cam,
	}
}

func addBiomeMaterials(dg *dualgrid.DualGrid) {
	for _, biome := range biomes {
		texture := image.NewRGBA(image.Rect(0, 0, tileSize, tileSize))
		draw.Draw(texture, texture.Bounds(), image.NewUniform(biome.color), image.Point{}, draw.Src)
		material, err := dualgrid.NewMaterialFromMask(
			tileSize,
			texture,
			assets.Images["softMask"],
			nil,
		)
		if err != nil {
			log.Fatalf("create %s material: %v", biome.name, err)
		}
		material.Name = biome.name
		dg.AddMaterial(material)
	}
}

func islandHeight(noise *perlinNoise, x, y int) float64 {
	height := noise.octaves(
		float64(x)/noiseScale,
		float64(y)/noiseScale,
		noiseOctaves,
	)
	normalizedHeight := max(0, min(1, 0.5+height*0.75))
	centerX := float64(worldWidth) / 2
	centerY := float64(worldHeight) / 2
	dx := (float64(x) + 0.5 - centerX) / centerX
	dy := (float64(y) + 0.5 - centerY) / centerY
	distanceSquared := dx*dx + dy*dy
	falloff := 0.75 * distanceSquared * distanceSquared
	return max(0, min(1, normalizedHeight-falloff))
}

func materialForHeight(height float64) dualgrid.TileType {
	switch {
	case height < 0.30:
		return materialWater
	case height < 0.37:
		return materialSand
	case height < 0.54:
		return materialGrass
	case height < 0.68:
		return materialDirt
	case height < 0.75:
		return materialStone
	default:
		return materialSnow
	}
}

func (g *game) Update() error {
	g.camera.Update()
	if inpututil.IsKeyJustPressed(ebiten.KeyG) {
		g.showDebug = !g.showDebug
	}
	return nil
}

func (g *game) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{R: 15, G: 20, B: 30, A: 255})
	worldView := g.camera.WorldView()
	opts := &ebiten.DrawImageOptions{}
	g.camera.ApplyTransforms(opts, 0, 0)
	g.renderer.Draw(screen, worldView, opts)
	if g.showDebug {
		g.renderer.DrawDebug(screen, worldView, opts)
	}
	controls := "Pan [WASD/MMB]  Zoom [Wheel]  Debug [G]"
	x := max(0, (screen.Bounds().Dx()-len(controls)*6)/2)
	ebitenutil.DebugPrintAt(screen, controls, x, 8)
}

func (g *game) Layout(outsideWidth, outsideHeight int) (int, int) {
	g.camera.Width = outsideWidth
	g.camera.Height = outsideHeight
	return outsideWidth, outsideHeight
}

func main() {
	ebiten.SetWindowSize(screenWidth, screenHeight)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowTitle("DualGrid - 512x512 Perlin Island")
	if err := ebiten.RunGame(newGame()); err != nil {
		log.Fatal(err)
	}
}
