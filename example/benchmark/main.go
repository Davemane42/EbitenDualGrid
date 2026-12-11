package main

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	assets "github.com/davemane42/EbitenDualGrid/example/assets"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	tileSize   = 16
	gridWidth  = 200
	gridHeight = 200
	screenW    = 640
	screenH    = 480

	warmupFrames = 10
	benchFrames  = 200
)

// totalExpectedFrames is the estimated total Update() calls for the full benchmark.
// warmup(10) + baseline(200) + 9 per-frame phases(9*200) + 3 batch phases(3)
// + 3 material phases(3) + 4 scale sizes * (1 setup + 200 drawto + 200 view)
const totalExpectedFrames = warmupFrames + benchFrames + 9*benchFrames + 3 + 3 + 4*(1+2*benchFrames)

const (
	MatRock      dualgrid.TileType = 0
	MatDarkRock  dualgrid.TileType = 1
	MatDarkGrass dualgrid.TileType = 2
	MatGrass     dualgrid.TileType = 3
	MatTallGrass dualgrid.TileType = 5
)

var out io.Writer

var matTextures []*ebiten.Image

type BenchGame struct {
	dg       dualgrid.DualGrid
	canvas   *ebiten.Image
	viewport *ebiten.Image
	frame    int
	phase    string

	memBefore   runtime.MemStats
	baselineB   uint64
	baselineA   uint64
	hasBaseline bool

	elapsed    time.Duration
	baselineNs int64

	scaleSizes  []int
	scaleIdx    int
	scaleDg     dualgrid.DualGrid
	scaleCanvas *ebiten.Image

	totalFrame int
	phaseName  string
}

func setupDualGrid(width, height int) dualgrid.DualGrid {
	dg := dualgrid.NewDualGrid(width, height, tileSize, MatGrass)

	rockMat, _ := dualgrid.NewMaterialFromMask(tileSize, matTextures[0], assets.Images["rockMask"], dualgrid.VariantMap{})
	dirtMat, _ := dualgrid.NewMaterialFromMask(tileSize, matTextures[1], assets.Images["rockMask"], dualgrid.VariantMap{})
	darkGrassMat, _ := dualgrid.NewMaterialFromMask(tileSize, matTextures[2], assets.Images["grassMask"], dualgrid.VariantRows{
		4: {dualgrid.RightEdge, dualgrid.BottomEdge, dualgrid.TopEdge, dualgrid.LeftEdge},
	})
	grassMat, _ := dualgrid.NewMaterialFromMask(tileSize, matTextures[3], assets.Images["softMask"], dualgrid.VariantMap{})
	greenGrass, _ := dualgrid.NewMaterialFromTilemap(tileSize, assets.Images["grassTilemap"], dualgrid.VariantMap{})
	tallGrass, _ := dualgrid.NewMaterialFromTilemap(
		tileSize,
		assets.Images["grass_tall"],
		dualgrid.VariantMap{},
		dualgrid.WithCellSize(tileSize, 2*tileSize),
	)

	dg.AddMaterial(rockMat)
	dg.AddMaterial(dirtMat)
	dg.AddMaterial(darkGrassMat)
	dg.AddMaterial(grassMat)
	dg.AddMaterial(greenGrass)
	dg.AddMaterial(tallGrass)

	fillPattern(&dg)
	return dg
}

func fillPattern(dg *dualgrid.DualGrid) {
	for x := range dg.WorldGrid.Width {
		for y := range dg.WorldGrid.Height {
			d := x - y
			switch {
			case d >= 1 && d <= 5:
				dg.SetCell(x, y, MatRock)
			case d >= -4 && d <= 10:
				dg.SetCell(x, y, MatDarkRock)
			case d >= -9 && d <= 15:
				dg.SetCell(x, y, MatDarkGrass)
			case d >= -19 && d <= -10:
				dg.SetCell(x, y, MatTallGrass)
			}
		}
	}
}

func drawChunkedTo(dg *dualgrid.DualGrid, dst *ebiten.Image, left, top int) {
	dst.Clear()
	bounds := dst.Bounds()
	worldView := image.Rect(left, top, left+bounds.Dx(), top+bounds.Dy())
	var opts ebiten.DrawImageOptions
	opts.GeoM.Translate(float64(-left), float64(-top))
	dg.DrawTo(dst, worldView, &opts)
}

func memDiff(before, after *runtime.MemStats) (bytes, allocs uint64) {
	return after.TotalAlloc - before.TotalAlloc, after.Mallocs - before.Mallocs
}

func (g *BenchGame) startBench(next string) {
	g.frame = 0
	g.phase = next
	g.elapsed = 0
	runtime.GC()
	runtime.ReadMemStats(&g.memBefore)
}

func (g *BenchGame) endBench(label string, ops int) {
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	totalB, totalA := memDiff(&g.memBefore, &after)
	n := uint64(ops)
	perOpB := totalB / n
	perOpA := totalA / n
	perOpNs := g.elapsed.Nanoseconds() / int64(ops)

	if !g.hasBaseline {
		fmt.Fprintf(out, "%-45s  %10s  per-op: %10s  %4d allocs\n",
			label, fmtDuration(perOpNs), fmtBytes(perOpB), perOpA)
		return
	}

	libB := perOpB - g.baselineB
	libA := perOpA - g.baselineA
	libNs := perOpNs - g.baselineNs
	if perOpB < g.baselineB {
		libB = 0
	}
	if perOpA < g.baselineA {
		libA = 0
	}
	if libNs < 0 {
		libNs = 0
	}
	fmt.Fprintf(out, "%-45s  %10s  per-op: %10s  %4d allocs  |  lib-only: %10s  %10s  %4d allocs\n",
		label, fmtDuration(perOpNs), fmtBytes(perOpB), perOpA, fmtDuration(libNs), fmtBytes(libB), libA)
}

// endBenchRaw reports one-shot measurements without subtracting the Ebiten baseline.
func (g *BenchGame) endBenchRaw(label string, ops int) {
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	totalB, totalA := memDiff(&g.memBefore, &after)
	n := uint64(ops)
	fmt.Fprintf(out, "%-45s  %10s  per-op: %10s  %4d allocs\n",
		label, fmtDuration(g.elapsed.Nanoseconds()/int64(ops)), fmtBytes(totalB/n), totalA/n)
}

func fmtDuration(ns int64) string {
	switch {
	case ns >= 1_000_000:
		return fmt.Sprintf("%.2f ms", float64(ns)/1e6)
	case ns >= 1_000:
		return fmt.Sprintf("%.2f us", float64(ns)/1e3)
	default:
		return fmt.Sprintf("%d ns", ns)
	}
}

func fmtBytes(b uint64) string {
	switch {
	case b >= 1_000_000_000:
		return fmt.Sprintf("%.2f GB", float64(b)/1e9)
	case b >= 1_000_000:
		return fmt.Sprintf("%.2f MB", float64(b)/1e6)
	case b >= 1_000:
		return fmt.Sprintf("%.2f KB", float64(b)/1e3)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

func (g *BenchGame) Update() error {
	g.totalFrame++
	switch g.phase {

	case "warmup":
		drawChunkedTo(&g.dg, g.canvas, 0, 0)
		g.frame++
		if g.frame >= warmupFrames {
			fmt.Fprintf(out, "Grid: %dx%d (%d cells)  |  Materials: %d  |  Frames: %d\n",
				gridWidth, gridHeight, gridWidth*gridHeight, len(g.dg.Layers), benchFrames)
			fmt.Fprintf(out, "Viewport: %dx%d\n\n", screenW, screenH)
			g.phaseName = "Ebiten baseline"
			g.startBench("baseline")
		}

	case "baseline":
		t := time.Now()
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			var after runtime.MemStats
			runtime.ReadMemStats(&after)
			totalB, totalA := memDiff(&g.memBefore, &after)
			g.baselineB = totalB / uint64(benchFrames)
			g.baselineA = totalA / uint64(benchFrames)
			g.baselineNs = g.elapsed.Nanoseconds() / int64(benchFrames)
			g.hasBaseline = true
			fmt.Fprintf(out, "%-45s  %10s  per-op: %10s  %4d allocs\n\n",
				fmt.Sprintf("Ebiten baseline (idle, %d frames)", benchFrames),
				fmtDuration(g.baselineNs), fmtBytes(g.baselineB), g.baselineA)
			g.phaseName = "DrawTo (dirty full grid)"
			g.startBench("chunked_dirty")
		}

	case "chunked_dirty":
		g.dg.MarkDirty()
		t := time.Now()
		drawChunkedTo(&g.dg, g.canvas, 0, 0)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("DrawTo (dirty chunks, full grid)", benchFrames)
			g.phaseName = "DrawTo (cached full grid)"
			g.startBench("chunked_clean")
		}

	case "chunked_clean":
		t := time.Now()
		drawChunkedTo(&g.dg, g.canvas, 0, 0)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("DrawTo (clean / cached full grid)", benchFrames)
			g.phaseName = "DrawTo (dirty viewport)"
			g.startBench("viewport_dirty")
		}

	case "viewport_dirty":
		g.dg.MarkDirty()
		t := time.Now()
		drawChunkedTo(&g.dg, g.viewport, 100, 100)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("DrawTo (dirty 640x480 viewport)", benchFrames)
			g.phaseName = "DrawTo (cached viewport)"
			g.startBench("viewport_clean")
		}

	case "viewport_clean":
		t := time.Now()
		drawChunkedTo(&g.dg, g.viewport, 100, 100)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("DrawTo (clean / cached viewport)", benchFrames)
			g.phaseName = "MarkRegionDirty (1x1)"
			g.startBench("redraw_region")
		}

	case "redraw_region":
		drawChunkedTo(&g.dg, g.canvas, 0, 0)
		t := time.Now()
		g.dg.MarkRegionDirty(gridWidth/2, gridHeight/2, 1, 1)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("MarkRegionDirty (1x1 tile)", benchFrames)
			g.phaseName = "MarkRegionDirty (8x8)"
			g.startBench("redraw_region_8x8")
		}

	case "redraw_region_8x8":
		t := time.Now()
		g.dg.MarkRegionDirty(gridWidth/2-4, gridHeight/2-4, 8, 8)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("MarkRegionDirty (8x8 tiles)", benchFrames)
			g.phaseName = "SetCell"
			g.startBench("setcell")
		}

	case "setcell":
		t := time.Now()
		for i := range 1000 {
			g.dg.SetCell(i%gridWidth, i/gridWidth%gridHeight, dualgrid.TileType(i%len(g.dg.Layers)))
		}
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench(fmt.Sprintf("SetCell (1000/frame x %d frames)", benchFrames), benchFrames)
			g.phaseName = "GetCell"
			g.startBench("getcell")
		}

	case "getcell":
		t := time.Now()
		for i := range 1000 {
			_ = g.dg.GetCell(i%gridWidth, i/gridWidth%gridHeight)
		}
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench(fmt.Sprintf("GetCell (1000/frame x %d frames)", benchFrames), benchFrames)
			g.phaseName = "FillRect"
			g.startBench("fillrect")
		}

	case "fillrect":
		t := time.Now()
		g.dg.WorldGrid.FillRect(10, 10, 50, 50, MatRock)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("FillRect (50x50)", benchFrames)
			g.phaseName = "Marshal"
			g.startBench("marshal")
		}

	case "marshal":
		t := time.Now()
		for range benchFrames {
			if _, err := g.dg.Marshal(); err != nil {
				return err
			}
		}
		g.elapsed += time.Since(t)
		g.endBench(fmt.Sprintf("Marshal (%d calls)", benchFrames), benchFrames)
		g.phaseName = "Unmarshal"
		g.startBench("unmarshal")

	case "unmarshal":
		data, err := g.dg.Marshal()
		if err != nil {
			return err
		}
		runtime.GC()
		runtime.ReadMemStats(&g.memBefore)
		t := time.Now()
		for range benchFrames {
			if _, err := dualgrid.Unmarshal(data); err != nil {
				return err
			}
		}
		g.elapsed += time.Since(t)
		g.endBench(fmt.Sprintf("Unmarshal (%d calls)", benchFrames), benchFrames)
		g.phaseName = "NewGridWithValue"
		g.startBench("newgrid")

	case "newgrid":
		t := time.Now()
		for range benchFrames {
			_ = dualgrid.NewGridWithValue(gridWidth, gridHeight, 0)
		}
		g.elapsed += time.Since(t)
		g.endBench(fmt.Sprintf("NewGridWithValue %dx%d (%d calls)", gridWidth, gridHeight, benchFrames), benchFrames)

		fmt.Fprintf(out, "\n--- Material Creation ---\n")
		g.phaseName = "NewMaterialFromTilemap"
		g.startBench("mat_tilemap")

	case "mat_tilemap":
		t := time.Now()
		for range benchFrames {
			dualgrid.NewMaterialFromTilemap(tileSize, assets.Images["grassTilemap"], dualgrid.VariantMap{})
		}
		g.elapsed += time.Since(t)
		g.endBenchRaw(fmt.Sprintf("NewMaterialFromTilemap (%d calls)", benchFrames), benchFrames)
		g.phaseName = "NewMaterialFromMask"
		g.startBench("mat_mask")

	case "mat_mask":
		t := time.Now()
		for range benchFrames {
			dualgrid.NewMaterialFromMask(tileSize, matTextures[0], assets.Images["rockMask"], dualgrid.VariantMap{})
		}
		g.elapsed += time.Since(t)
		g.endBenchRaw(fmt.Sprintf("NewMaterialFromMask (%d calls)", benchFrames), benchFrames)
		g.phaseName = "NewMaterialFromMask+variants"
		g.startBench("mat_mask_var")

	case "mat_mask_var":
		variants := dualgrid.VariantRows{
			4: {dualgrid.RightEdge, dualgrid.BottomEdge, dualgrid.TopEdge, dualgrid.LeftEdge},
		}
		t := time.Now()
		for range benchFrames {
			dualgrid.NewMaterialFromMask(tileSize, matTextures[2], assets.Images["grassMask"], variants)
		}
		g.elapsed += time.Since(t)
		g.endBenchRaw(fmt.Sprintf("NewMaterialFromMask+variants (%d calls)", benchFrames), benchFrames)

		fmt.Fprintf(out, "\n--- Scaling (DrawTo full grid, %d materials) ---\n", len(g.dg.Layers))
		g.scaleSizes = []int{50, 100, 200, 500}
		g.scaleIdx = 0
		g.phaseName = fmt.Sprintf("Scaling: setup (%dx%d)", g.scaleSizes[0], g.scaleSizes[0])
		g.phase = "scale_setup"

	case "scale_setup":
		size := g.scaleSizes[g.scaleIdx]
		g.scaleDg = setupDualGrid(size, size)
		g.scaleCanvas = ebiten.NewImage((size+1)*tileSize, (size+1)*tileSize)
		drawChunkedTo(&g.scaleDg, g.scaleCanvas, 0, 0)
		g.phaseName = fmt.Sprintf("Scaling: DrawTo (%dx%d)", size, size)
		g.startBench("scale_drawto")

	case "scale_drawto":
		g.scaleDg.MarkDirty()
		t := time.Now()
		drawChunkedTo(&g.scaleDg, g.scaleCanvas, 0, 0)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			size := g.scaleSizes[g.scaleIdx]
			g.endBench(fmt.Sprintf("DrawTo %dx%d (%d cells)", size, size, size*size), benchFrames)
			g.phaseName = fmt.Sprintf("Scaling: DrawTo (%dx%d)", size, size)
			g.startBench("scale_view")
		}

	case "scale_view":
		t := time.Now()
		drawChunkedTo(&g.scaleDg, g.viewport, 0, 0)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			size := g.scaleSizes[g.scaleIdx]
			g.endBench(fmt.Sprintf("DrawTo %dx%d (640x480 vp)", size, size), benchFrames)

			g.scaleIdx++
			if g.scaleIdx < len(g.scaleSizes) {
				nextSize := g.scaleSizes[g.scaleIdx]
				g.phaseName = fmt.Sprintf("Scaling: setup (%dx%d)", nextSize, nextSize)
				g.phase = "scale_setup"
			} else {
				fmt.Fprintln(out)
				var m runtime.MemStats
				runtime.GC()
				runtime.ReadMemStats(&m)
				fmt.Fprintf(out, "=== Heap Snapshot ===\n")
				fmt.Fprintf(out, "  HeapAlloc:   %s\n", fmtBytes(m.HeapAlloc))
				fmt.Fprintf(out, "  HeapInuse:   %s\n", fmtBytes(m.HeapInuse))
				fmt.Fprintf(out, "  HeapObjects: %d\n", m.HeapObjects)
				fmt.Fprintf(out, "  NumGC:       %d\n", m.NumGC)
				g.phaseName = "Done"
				g.phase = "done"
			}
		}

	case "done":
		return ebiten.Termination
	}

	return nil
}

func (g *BenchGame) Draw(screen *ebiten.Image) {
	screen.Fill(color.RGBA{30, 30, 40, 255})

	progress := float32(g.totalFrame) / float32(totalExpectedFrames)
	if progress > 1 {
		progress = 1
	}

	barX := float32(20)
	barY := float32(screenH/2 - 10)
	barW := float32(screenW - 40)
	barH := float32(20)

	vector.DrawFilledRect(screen, barX, barY, barW, barH, color.RGBA{60, 60, 80, 255}, false)
	vector.DrawFilledRect(screen, barX, barY, barW*progress, barH, color.RGBA{100, 200, 120, 255}, false)
	vector.StrokeRect(screen, barX, barY, barW, barH, 1, color.RGBA{180, 180, 200, 255}, false)

	pct := int(progress * 100)
	tps := ebiten.TPS()
	elapsedSec := g.totalFrame / tps
	estimatedSec := totalExpectedFrames / tps
	label := fmt.Sprintf("%s  [%d%%]  %02d:%02d / %02d:%02d", g.phaseName, pct, elapsedSec/60, elapsedSec%60, estimatedSec/60, estimatedSec%60)
	ebitenutil.DebugPrintAt(screen, label, int(barX), int(barY)-16)
}
func (g *BenchGame) Layout(_, _ int) (int, int) { return screenW, screenH }

func main() {
	runtime.GOMAXPROCS(1)

	_, srcFile, _, _ := runtime.Caller(0)
	dir := filepath.Dir(srcFile)
	filename := filepath.Join(dir, time.Now().Format("2006-01-02_15-04-05")+".txt")
	f, err := os.Create(filename)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	out = io.MultiWriter(os.Stdout, f)

	matTextures = make([]*ebiten.Image, assets.Images["materialTypes"].Bounds().Dx()/tileSize)
	for i := range matTextures {
		matTextures[i] = assets.Images["materialTypes"].SubImage(
			image.Rect(i*tileSize, 0, i*tileSize+tileSize, tileSize),
		).(*ebiten.Image)
	}

	ebiten.SetWindowSize(screenW, screenH)
	ebiten.SetWindowTitle("DualGrid Benchmark")

	var mBefore, mAfter runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&mBefore)
	tSetup := time.Now()
	dg := setupDualGrid(gridWidth, gridHeight)
	setupDur := time.Since(tSetup)
	runtime.ReadMemStats(&mAfter)
	bytes, allocs := memDiff(&mBefore, &mAfter)
	fmt.Fprintf(out, "%-45s  %10s  %10s  %6d allocs\n\n",
		fmt.Sprintf("Setup (%dx%d, %d materials)", gridWidth, gridHeight, len(dg.Layers)),
		fmtDuration(setupDur.Nanoseconds()), fmtBytes(bytes), allocs)

	canvas := ebiten.NewImage((gridWidth+1)*tileSize, (gridHeight+1)*tileSize)
	viewport := ebiten.NewImage(screenW, screenH)

	game := &BenchGame{
		dg:        dg,
		canvas:    canvas,
		viewport:  viewport,
		phase:     "warmup",
		phaseName: "Warmup",
	}

	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
