package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	ebitenrender "github.com/davemane42/EbitenDualGrid/ebiten"
	assets "github.com/davemane42/EbitenDualGrid/example/internal/assets"
	cpurender "github.com/davemane42/EbitenDualGrid/image"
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
)

// benchFrames is configurable with -frames; the default matches the historical
// 200-frame measurements.
var benchFrames = 200

// totalExpectedFrames is the estimated total Update()/step calls for the full
// benchmark. It is computed in main after parsing -frames.
var totalExpectedFrames int

const (
	MatRock      dualgrid.TileType = 0
	MatDarkRock  dualgrid.TileType = 1
	MatDarkGrass dualgrid.TileType = 2
	MatGrass     dualgrid.TileType = 3
	MatTallGrass dualgrid.TileType = 5
)

var out io.Writer

var matTextures []image.Image

type benchBackend interface {
	Name() string
	NewRenderer(dg *dualgrid.DualGrid) benchRenderer
	NewTarget(width, height int) benchTarget
}

type benchRenderer interface {
	Draw(dst benchTarget, left, top int)
	Close()
}

type benchTarget interface {
	Clear()
	Bounds() image.Rectangle
	Deallocate()
}

type ebitenBackend struct{}

func (ebitenBackend) Name() string { return "Ebiten" }

func (ebitenBackend) NewRenderer(dg *dualgrid.DualGrid) benchRenderer {
	return &ebitenRenderer{renderer: ebitenrender.NewRenderer(dg)}
}

func (ebitenBackend) NewTarget(width, height int) benchTarget {
	return &ebitenTarget{image: ebiten.NewImage(width, height)}
}

type ebitenRenderer struct {
	renderer *ebitenrender.Renderer
}

func (r *ebitenRenderer) Draw(dst benchTarget, left, top int) {
	target, ok := dst.(*ebitenTarget)
	if !ok || target.image == nil || r.renderer == nil {
		return
	}
	bounds := target.image.Bounds()
	worldView := image.Rect(left, top, left+bounds.Dx(), top+bounds.Dy())
	var opts ebiten.DrawImageOptions
	opts.GeoM.Translate(float64(-left), float64(-top))
	r.renderer.Draw(target.image, worldView, &opts)
}

func (r *ebitenRenderer) Close() {
	if r.renderer != nil {
		r.renderer.Close()
		r.renderer = nil
	}
}

type ebitenTarget struct {
	image *ebiten.Image
}

func (t *ebitenTarget) Clear() {
	if t.image != nil {
		t.image.Clear()
	}
}

func (t *ebitenTarget) Bounds() image.Rectangle {
	if t.image == nil {
		return image.Rectangle{}
	}
	return t.image.Bounds()
}

func (t *ebitenTarget) Deallocate() {
	if t.image != nil {
		t.image.Deallocate()
		t.image = nil
	}
}

type cpuBackend struct{}

func (cpuBackend) Name() string { return "CPU" }

func (cpuBackend) NewRenderer(dg *dualgrid.DualGrid) benchRenderer {
	return &cpuRenderer{renderer: cpurender.NewRenderer(dg)}
}

func (cpuBackend) NewTarget(width, height int) benchTarget {
	return &cpuTarget{image: image.NewRGBA(image.Rect(0, 0, width, height))}
}

type cpuRenderer struct {
	renderer *cpurender.Renderer
}

func (r *cpuRenderer) Draw(dst benchTarget, left, top int) {
	target, ok := dst.(*cpuTarget)
	if !ok || target.image == nil || r.renderer == nil {
		return
	}
	bounds := target.image.Bounds()
	worldView := image.Rect(left, top, left+bounds.Dx(), top+bounds.Dy())
	r.renderer.Draw(target.image, worldView)
}

func (r *cpuRenderer) Close() {
	if r.renderer != nil {
		r.renderer.Close()
		r.renderer = nil
	}
}

type cpuTarget struct {
	image *image.RGBA
}

func (t *cpuTarget) Clear() {
	if t.image != nil {
		clear(t.image.Pix)
	}
}

func (t *cpuTarget) Bounds() image.Rectangle {
	if t.image == nil {
		return image.Rectangle{}
	}
	return t.image.Bounds()
}

func (t *cpuTarget) Deallocate() {
	t.image = nil
}

func parseBackend(name string) (benchBackend, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "ebiten":
		return ebitenBackend{}, nil
	case "cpu", "image":
		return cpuBackend{}, nil
	default:
		return nil, fmt.Errorf("unknown renderer %q (want ebiten or cpu)", name)
	}
}

type progressPrinter struct {
	out       io.Writer
	current   int
	total     int
	phase     string
	drawn     bool
	lastDraw  time.Time
	startedAt time.Time
}

func newProgressPrinter(out io.Writer, total int) *progressPrinter {
	return &progressPrinter{
		out:       out,
		total:     total,
		startedAt: time.Now(),
	}
}

func (p *progressPrinter) Update(phase string, current int) {
	if p == nil {
		return
	}
	if current > p.total {
		current = p.total
	}
	p.current = current
	phaseChanged := phase != p.phase
	if phaseChanged {
		p.phase = phase
	}
	now := time.Now()
	if !phaseChanged && p.drawn && now.Sub(p.lastDraw) < 100*time.Millisecond && current < p.total {
		return
	}
	p.lastDraw = now
	p.draw()
}

func (p *progressPrinter) draw() {
	if p == nil {
		return
	}
	percent := 0
	if p.total > 0 {
		percent = p.current * 100 / p.total
	}
	const barWidth = 30
	filled := percent * barWidth / 100
	if filled > barWidth {
		filled = barWidth
	}
	bar := strings.Repeat("#", filled) + strings.Repeat("-", barWidth-filled)
	elapsed := time.Since(p.startedAt).Round(time.Second)
	fmt.Fprintf(
		p.out,
		"\r\x1b[2K[%s] %3d%%  %-42s  %s",
		bar,
		percent,
		p.phase,
		elapsed,
	)
	p.drawn = true
}

func (p *progressPrinter) ClearLine() {
	if p == nil || !p.drawn {
		return
	}
	fmt.Fprint(p.out, "\r\x1b[2K")
	p.drawn = false
}

func (p *progressPrinter) Finish() {
	if p == nil {
		return
	}
	p.Update("Done", p.total)
	p.draw()
	fmt.Fprintln(p.out)
	p.drawn = false
}

type reportingWriter struct {
	dst      io.Writer
	progress *progressPrinter
}

func (w *reportingWriter) Write(p []byte) (int, error) {
	if w.progress != nil {
		w.progress.ClearLine()
	}
	return w.dst.Write(p)
}

type BenchGame struct {
	backend  benchBackend
	dg       *dualgrid.DualGrid
	renderer benchRenderer
	canvas   benchTarget
	viewport benchTarget
	frame    int
	phase    string

	memBefore   runtime.MemStats
	baselineB   uint64
	baselineA   uint64
	hasBaseline bool

	elapsed    time.Duration
	baselineNs int64

	scaleSizes    []int
	scaleIdx      int
	scaleDg       *dualgrid.DualGrid
	scaleRenderer benchRenderer
	scaleCanvas   benchTarget

	totalFrame int
	phaseName  string
	progress   *progressPrinter
	done       bool
}

func setupDualGrid(width, height int) *dualgrid.DualGrid {
	dg := dualgrid.NewDualGrid(width, height, tileSize, MatGrass)

	rockMat, _ := dualgrid.NewMaterialFromMask(tileSize, matTextures[0], assets.Images["rockMask"], nil)
	dirtMat, _ := dualgrid.NewMaterialFromMask(tileSize, matTextures[1], assets.Images["rockMask"], nil)
	darkGrassMat, _ := dualgrid.NewMaterialFromMask(tileSize, matTextures[2], assets.Images["grassMask"], dualgrid.VariantRows{
		4: {dualgrid.RightEdge, dualgrid.BottomEdge, dualgrid.TopEdge, dualgrid.LeftEdge},
	})
	grassMat, _ := dualgrid.NewMaterialFromMask(tileSize, matTextures[3], assets.Images["softMask"], nil)
	greenGrass, _ := dualgrid.NewMaterialFromTilemap(tileSize, assets.Images["grassTilemap"], nil)
	tallGrass, _ := dualgrid.NewMaterialFromTilemap(
		tileSize,
		assets.Images["grass_tall"],
		nil,
		dualgrid.WithCellSize(tileSize, 2*tileSize),
	)

	dg.AddMaterial(rockMat)
	dg.AddMaterial(dirtMat)
	dg.AddMaterial(darkGrassMat)
	dg.AddMaterial(grassMat)
	dg.AddMaterial(greenGrass)
	dg.AddMaterial(tallGrass)

	fillPattern(dg)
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

func drawChunkedTo(renderer benchRenderer, dst benchTarget, left, top int) {
	dst.Clear()
	renderer.Draw(dst, left, top)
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

// endBenchRaw reports one-shot measurements without subtracting the renderer baseline.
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
	if g.done {
		return ebiten.Termination
	}
	if err := g.step(); err != nil {
		return err
	}
	if g.done {
		return ebiten.Termination
	}
	return nil
}

func runHeadless(game *BenchGame) error {
	for !game.done {
		if err := game.step(); err != nil {
			return err
		}
	}
	return nil
}

func (g *BenchGame) step() error {
	g.totalFrame++
	switch g.phase {

	case "warmup":
		drawChunkedTo(g.renderer, g.canvas, 0, 0)
		g.frame++
		if g.frame >= warmupFrames {
			fmt.Fprintf(out, "Grid: %dx%d (%d cells)  |  Materials: %d  |  Frames: %d\n",
				gridWidth, gridHeight, gridWidth*gridHeight, len(g.dg.Layers), benchFrames)
			fmt.Fprintf(out, "Viewport: %dx%d\n\n", screenW, screenH)
			g.phaseName = fmt.Sprintf("%s baseline", g.backend.Name())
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
				fmt.Sprintf("%s baseline (idle, %d frames)", g.backend.Name(), benchFrames),
				fmtDuration(g.baselineNs), fmtBytes(g.baselineB), g.baselineA)
			g.phaseName = "DrawTo (dirty full grid)"
			g.startBench("chunked_dirty")
		}

	case "chunked_dirty":
		g.dg.MarkDirty()
		t := time.Now()
		drawChunkedTo(g.renderer, g.canvas, 0, 0)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("DrawTo (dirty chunks, full grid)", benchFrames)
			g.phaseName = "DrawTo (cached full grid)"
			g.startBench("chunked_clean")
		}

	case "chunked_clean":
		t := time.Now()
		drawChunkedTo(g.renderer, g.canvas, 0, 0)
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
		drawChunkedTo(g.renderer, g.viewport, 100, 100)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("DrawTo (dirty 640x480 viewport)", benchFrames)
			g.phaseName = "DrawTo (cached viewport)"
			g.startBench("viewport_clean")
		}

	case "viewport_clean":
		t := time.Now()
		drawChunkedTo(g.renderer, g.viewport, 100, 100)
		g.elapsed += time.Since(t)
		g.frame++
		if g.frame >= benchFrames {
			g.endBench("DrawTo (clean / cached viewport)", benchFrames)
			g.phaseName = "MarkRegionDirty (1x1)"
			g.startBench("redraw_region")
		}

	case "redraw_region":
		drawChunkedTo(g.renderer, g.canvas, 0, 0)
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
			dualgrid.NewMaterialFromTilemap(tileSize, assets.Images["grassTilemap"], nil)
		}
		g.elapsed += time.Since(t)
		g.endBenchRaw(fmt.Sprintf("NewMaterialFromTilemap (%d calls)", benchFrames), benchFrames)
		g.phaseName = "NewMaterialFromMask"
		g.startBench("mat_mask")

	case "mat_mask":
		t := time.Now()
		for range benchFrames {
			dualgrid.NewMaterialFromMask(tileSize, matTextures[0], assets.Images["rockMask"], nil)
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
		if g.scaleRenderer != nil {
			g.scaleRenderer.Close()
			g.scaleRenderer = nil
		}
		if g.scaleCanvas != nil {
			g.scaleCanvas.Deallocate()
			g.scaleCanvas = nil
		}
		if g.renderer != nil {
			g.renderer.Close()
			g.renderer = nil
		}
		if g.canvas != nil {
			g.canvas.Deallocate()
			g.canvas = nil
		}
		runtime.GC()
		size := g.scaleSizes[g.scaleIdx]
		g.scaleDg = setupDualGrid(size, size)
		g.scaleRenderer = g.backend.NewRenderer(g.scaleDg)
		g.scaleCanvas = g.backend.NewTarget((size+1)*tileSize, (size+1)*tileSize)
		drawChunkedTo(g.scaleRenderer, g.scaleCanvas, 0, 0)
		g.phaseName = fmt.Sprintf("Scaling: DrawTo (%dx%d)", size, size)
		g.startBench("scale_drawto")

	case "scale_drawto":
		g.scaleDg.MarkDirty()
		t := time.Now()
		drawChunkedTo(g.scaleRenderer, g.scaleCanvas, 0, 0)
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
		drawChunkedTo(g.scaleRenderer, g.viewport, 0, 0)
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
		g.done = true
	}

	if g.progress != nil {
		g.progress.Update(g.phaseName, g.totalFrame)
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

	rendererName := flag.String("renderer", "ebiten", "renderer backend to benchmark: ebiten or cpu")
	frames := flag.Int("frames", benchFrames, "frames/iterations per benchmark phase")
	flag.Parse()
	if *frames <= 0 {
		log.Fatal("-frames must be positive")
	}
	benchFrames = *frames
	totalExpectedFrames = warmupFrames + benchFrames + 9*benchFrames + 3 + 3 + 4*(1+2*benchFrames)

	backend, err := parseBackend(*rendererName)
	if err != nil {
		log.Fatal(err)
	}

	_, srcFile, _, _ := runtime.Caller(0)
	dir := filepath.Dir(srcFile)
	filename := filepath.Join(dir, time.Now().Format("2006-01-02_15-04-05")+".txt")
	f, err := os.Create(filename)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	progress := newProgressPrinter(os.Stderr, totalExpectedFrames)
	out = &reportingWriter{
		dst:      io.MultiWriter(os.Stdout, f),
		progress: progress,
	}

	matTextures = assets.TileStrip("materialTypes", tileSize)

	fmt.Fprintf(out, "Renderer: %s\n", backend.Name())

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

	canvas := backend.NewTarget((gridWidth+1)*tileSize, (gridHeight+1)*tileSize)
	viewport := backend.NewTarget(screenW, screenH)

	game := &BenchGame{
		backend:   backend,
		dg:        dg,
		renderer:  backend.NewRenderer(dg),
		canvas:    canvas,
		viewport:  viewport,
		phase:     "warmup",
		phaseName: "Warmup",
		progress:  progress,
	}
	progress.Update("Warmup", 0)

	if backend.Name() == "Ebiten" {
		ebiten.SetWindowSize(screenW, screenH)
		ebiten.SetWindowTitle("DualGrid Benchmark")
		if err := ebiten.RunGame(game); err != nil {
			log.Fatal(err)
		}
	} else {
		if err := runHeadless(game); err != nil {
			log.Fatal(err)
		}
	}
	progress.Finish()
}
