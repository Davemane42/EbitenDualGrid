package main

import (
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

var (
	showCorners  bool
	showGrid     bool
	showTextures bool

	selectedMaterial int
	materialsColors  []color.Color

	tileSize = 16

	currentMode    Mode
	currentModeIdx int

	sourceDir = func() string {
		_, f, _, _ := runtime.Caller(0)
		return filepath.Dir(f)
	}()
)

type Game struct {
	DualGrid dualgrid.DualGrid
	Camera   Camera
}

func (g *Game) switchMode(mode Mode) {
	currentMode = mode
	selectedMaterial = 0
	g.DualGrid = mode.Setup()
	gridW := (g.DualGrid.WorldGrid.Width + 1) * g.DualGrid.TileSize
	gridH := (g.DualGrid.WorldGrid.Height + 1) * g.DualGrid.TileSize

	g.Camera.LookAt(float64(gridW/2), float64(gridH/2))
}

func (g *Game) Update() error {
	g.Camera.Update()
	wx, wy := g.Camera.ScreenToWorld(ebiten.CursorPosition())
	tmx := (int(wx) - g.DualGrid.TileSize/2) / g.DualGrid.TileSize
	tmy := (int(wy) - g.DualGrid.TileSize/2) / g.DualGrid.TileSize

	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) && g.DualGrid.InBounds(tmx, tmy) {
		g.DualGrid.SetCell(tmx, tmy, dualgrid.TileType(selectedMaterial))
		g.DualGrid.MarkRegionDirty(tmx, tmy, 1, 1)
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) && g.DualGrid.InBounds(tmx, tmy) {
		g.DualGrid.SetCell(tmx, tmy, g.DualGrid.DefaultMaterial)
		g.DualGrid.MarkRegionDirty(tmx, tmy, 1, 1)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		g.DualGrid.DefaultMaterial = dualgrid.TileType(selectedMaterial)
		g.DualGrid.WorldGrid = dualgrid.NewGridWithValue(
			g.DualGrid.WorldGrid.Width,
			g.DualGrid.WorldGrid.Height,
			g.DualGrid.DefaultMaterial,
		)
		g.DualGrid.MarkDirty()
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		currentModeIdx = (currentModeIdx + 1) % len(modes)
		g.switchMode(modes[currentModeIdx])
	}

	if _, y := ebiten.Wheel(); y != 0 {
		if y > 0 {
			selectedMaterial = (selectedMaterial + 1) % len(g.DualGrid.Layers)
		} else {
			selectedMaterial--
			if selectedMaterial < 0 {
				selectedMaterial = len(g.DualGrid.Layers) - 1
			}
		}
	}
	for i, key := range []ebiten.Key{ebiten.Key1, ebiten.Key2, ebiten.Key3, ebiten.Key4, ebiten.Key5, ebiten.Key6, ebiten.Key7, ebiten.Key8, ebiten.Key9} {
		if i < len(g.DualGrid.Layers) && inpututil.IsKeyJustPressed(key) {
			selectedMaterial = i
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyC) {
		showCorners = !showCorners
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyG) {
		showGrid = !showGrid
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyM) {
		showTextures = !showTextures
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyS) {
		filename := filepath.Join(sourceDir, currentMode.GetName()+".bin")
		data, err := g.DualGrid.Marshal()
		if err != nil {
			log.Println("save failed:", err)
		} else if err := os.WriteFile(filename, data, 0644); err != nil {
			log.Println("save failed:", err)
		} else {
			log.Println("grid saved to", filename)
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyL) {
		filename := filepath.Join(sourceDir, currentMode.GetName()+".bin")
		data, err := os.ReadFile(filename)
		if err != nil {
			log.Println("load failed:", err)
		} else if loaded, err := dualgrid.Unmarshal(data); err != nil {
			log.Println("load failed:", err)
		} else {
			// The loaded grid has empty materials; reuse textures by name.
			for i, mat := range loaded.Layers {
				if existing, ok := g.DualGrid.GetMaterial(mat.Name); ok {
					loaded.Layers[i] = existing
				}
			}
			g.DualGrid = *loaded
			log.Println("grid loaded from", filename)
		}
	}

	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{24, 20, 37, 255})
	viewLeft, viewTop := g.Camera.ScreenToWorld(0, 0)
	viewRight, viewBottom := g.Camera.ScreenToWorld(screen.Bounds().Dx(), screen.Bounds().Dy())
	worldView := image.Rect(
		int(math.Floor(viewLeft)),
		int(math.Floor(viewTop)),
		int(math.Ceil(viewRight)),
		int(math.Ceil(viewBottom)),
	)
	opts := &ebiten.DrawImageOptions{}
	g.Camera.ApplyTransforms(opts, 0, 0)
	g.DualGrid.DrawTo(screen, worldView, opts)

	if showGrid {
		g.DualGrid.DrawDebugTo(screen, worldView, opts)
	}
	if showCorners {
		halfTile := g.DualGrid.TileSize / 2
		co := 2 * float32(g.Camera.Scale)
		for x := range g.DualGrid.WorldGrid.Width + 1 {
			xPos := float64(halfTile + x*g.DualGrid.TileSize)
			for y := range g.DualGrid.WorldGrid.Height + 1 {
				yPos := float64(halfTile + y*g.DualGrid.TileSize)
				sx, sy := g.Camera.WorldToScreen(xPos, yPos)
				tl := g.DualGrid.DefaultMaterial
				tr, bl, br := tl, tl, tl

				if x >= 1 && y >= 1 {
					tl = g.DualGrid.GetCell(x-1, y-1)
				}
				if x < g.DualGrid.WorldGrid.Width && y >= 1 {
					tr = g.DualGrid.GetCell(x, y-1)
				}
				if x >= 1 && y < g.DualGrid.WorldGrid.Height {
					bl = g.DualGrid.GetCell(x-1, y)
				}
				if x < g.DualGrid.WorldGrid.Width && y < g.DualGrid.WorldGrid.Height {
					br = g.DualGrid.GetCell(x, y)
				}

				vector.DrawFilledCircle(screen, float32(sx)-co, float32(sy)-co, 1, materialsColors[tl], false)
				vector.DrawFilledCircle(screen, float32(sx)+co, float32(sy)-co, 1, materialsColors[tr], false)
				vector.DrawFilledCircle(screen, float32(sx)-co, float32(sy)+co, 1, materialsColors[bl], false)
				vector.DrawFilledCircle(screen, float32(sx)+co, float32(sy)+co, 1, materialsColors[br], false)
			}
		}
	}

	if showTextures {
		var textureWidth int
		textureHeight := 1
		for _, mat := range g.DualGrid.Layers {
			textureWidth = max(textureWidth, mat.TileCount*(mat.Width+1))
			textureHeight += mat.Height + 1
		}
		vector.DrawFilledRect(
			screen,
			0,
			0,
			float32(textureWidth),
			float32(textureHeight),
			color.White,
			false,
		)
		yPos := 1
		opts := &ebiten.DrawImageOptions{}
		for _, mat := range g.DualGrid.Layers {
			for x := range mat.TileCount {
				xPos := x * (mat.Width + 1)
				opts.GeoM.Reset()
				opts.GeoM.Translate(float64(xPos), float64(yPos))
				vector.DrawFilledRect(
					screen,
					float32(xPos),
					float32(yPos),
					float32(mat.Width),
					float32(mat.Height),
					color.Black,
					false,
				)
				source := mat.Texture.SubImage(image.Rect(
					x*mat.Width,
					0,
					(x+1)*mat.Width,
					mat.Height,
				)).(*ebiten.Image)
				screen.DrawImage(source, opts)
			}
			yPos += mat.Height + 1
		}
	}

	selectedMat := g.DualGrid.Layers[selectedMaterial]
	yPos := screen.Bounds().Dy() - selectedMat.Height - 1
	vector.StrokeRect(
		screen,
		1,
		float32(yPos),
		float32(selectedMat.Width)+1,
		float32(selectedMat.Height)+1,
		1,
		materialsColors[selectedMaterial],
		false,
	)
	opts = &ebiten.DrawImageOptions{}
	opts.GeoM.Translate(1, float64(yPos))
	preview := selectedMat.Texture.SubImage(image.Rect(
		15*selectedMat.Width,
		0,
		16*selectedMat.Width,
		selectedMat.Height,
	)).(*ebiten.Image)
	screen.DrawImage(preview, opts)

	modeText := "Mode: " + currentMode.GetName() + " [Tab]"
	ebitenutil.DebugPrintAt(screen, modeText, screen.Bounds().Dx()-len(modeText)*6-8, screen.Bounds().Dy()-12-8)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int) {
	g.Camera.Width = outsideWidth
	g.Camera.Height = outsideHeight
	return outsideWidth, outsideHeight
}

func main() {

	worldWidth := 30 * tileSize
	worldHeight := 20 * tileSize

	game := &Game{Camera: NewCamera(2.0, worldWidth, worldHeight)}
	game.switchMode(modes[0])

	fmt.Print("EbitenDualGrid Info:\n",
		"  Tab              Switch between Dungeon and Nature mode\n",
		"  1-9              Select material by number\n",
		"  MouseWheel       Scroll through available materials\n",
		"  Left Click       Place selected material\n",
		"  Right Click      Erase (place default material)\n",
		"  Middle Mouse     Pan around\n",
		"  PageUp/PageDown  Zoom in/out\n",
		"  R                Reset grid with selected material as default\n",
		"  S                Save grid to grid.bin\n",
		"  L                Load grid from grid.bin\n",
		"  G                Display the grid and chunk borders\n",
		"  C                Display the grid true values\n",
		"  M                Display the computed materials\n",
	)

	ebiten.SetWindowSize(worldWidth*2, worldHeight*2)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowTitle("DualGrid")
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
