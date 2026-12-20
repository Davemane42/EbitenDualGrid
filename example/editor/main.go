package main

import (
	"fmt"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"runtime"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	ebitenrender "github.com/davemane42/EbitenDualGrid/ebiten"
	"github.com/davemane42/EbitenDualGrid/example/internal/camera"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	hotbarSlotWidth   = 44
	hotbarSlotHeight  = 48
	hotbarPreviewSize = 32
	hotbarBottomGap   = 8
	tileSize          = 16
)

var (
	showCorners   bool
	showGrid      bool
	showWorldGrid bool
	showTextures  bool

	selectedMaterial    int
	materialsColors     []color.Color
	hotbarPreviewShapes = map[int]dualgrid.Shape{}

	voidColor = color.RGBA{R: 24, G: 20, B: 37, A: 255}

	currentMode    Mode
	currentModeIdx int

	sourceDir = func() string {
		_, f, _, _ := runtime.Caller(0)
		return filepath.Dir(f)
	}()
)

type Game struct {
	DualGrid *dualgrid.DualGrid
	Renderer *ebitenrender.Renderer
	Camera   camera.Camera
}

func (g *Game) switchMode(mode Mode) {
	currentMode = mode
	selectedMaterial = 0
	hotbarPreviewShapes = map[int]dualgrid.Shape{}
	g.setGrid(mode.Setup(), true)
}

func (g *Game) setGrid(dg *dualgrid.DualGrid, center bool) {
	if g.Renderer != nil {
		g.Renderer.Close()
	}
	g.DualGrid = dg
	g.Renderer = ebitenrender.NewRenderer(dg)
	gridW := (g.DualGrid.WorldGrid.Width + 1) * g.DualGrid.TileSize
	gridH := (g.DualGrid.WorldGrid.Height + 1) * g.DualGrid.TileSize
	g.Camera.SetWorldSize(gridW, gridH)
	if center {
		g.Camera.LookAt(float64(gridW/2), float64(gridH/2))
	}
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

	for i, key := range []ebiten.Key{
		ebiten.Key1, ebiten.Key2, ebiten.Key3,
		ebiten.Key4, ebiten.Key5, ebiten.Key6,
		ebiten.Key7, ebiten.Key8, ebiten.Key9,
	} {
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
	if inpututil.IsKeyJustPressed(ebiten.KeyW) {
		showWorldGrid = !showWorldGrid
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
			if err := restoreMaterials(loaded, g.DualGrid); err != nil {
				log.Println("load failed:", err)
			} else {
				g.setGrid(loaded, false)
				log.Println("grid loaded from", filename)
			}
		}
	}

	return nil
}

func restoreMaterials(loaded, current *dualgrid.DualGrid) error {
	if len(loaded.Layers) != len(current.Layers) {
		return fmt.Errorf("saved grid has %d materials, current mode has %d", len(loaded.Layers), len(current.Layers))
	}
	for i, layer := range loaded.Layers {
		if layer.Name == "" {
			// Saves made before materials were named used the current layer order.
			loaded.Layers[i] = current.Layers[i]
			continue
		}
		material, ok := current.GetMaterial(layer.Name)
		if !ok {
			return fmt.Errorf("material %q is not available in the current mode", layer.Name)
		}
		loaded.Layers[i] = material
	}
	return nil
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int) {
	g.Camera.Width = outsideWidth
	g.Camera.Height = outsideHeight
	return outsideWidth, outsideHeight
}

func main() {

	worldWidth := 30 * tileSize
	worldHeight := 20 * tileSize

	game := &Game{Camera: camera.New(2.0, worldWidth, worldHeight)}
	game.switchMode(modes[0])

	fmt.Print("EbitenDualGrid Info:\n",
		"  Switch mode      [Tab]\n",
		"  Select material  [1-9]\n",
		"  Place material   [Left Click]\n",
		"  Erase            [Right Click]\n",
		"  Pan              [Middle Mouse]\n",
		"  Zoom             [Mouse Wheel]\n",
		"  Reset            [R]\n",
		"  Save             [S]\n",
		"  Load             [L]\n",
		"  Grid/chunks      [G]\n",
		"  World grid       [W]\n",
		"  Corner values    [C]\n",
		"  Materials        [M]\n",
	)

	ebiten.SetWindowSize(worldWidth*2, worldHeight*2)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowTitle("DualGrid")
	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
