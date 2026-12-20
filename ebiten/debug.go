package ebitenrender

import (
	dualgrid "github.com/davemane42/EbitenDualGrid"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func strokeDebugRect(dst *ebiten.Image, geoM ebiten.GeoM, debugRect dualgrid.DebugRect) {
	x0, y0 := geoM.Apply(
		float64(debugRect.Rect.Min.X),
		float64(debugRect.Rect.Min.Y),
	)
	x1, y1 := geoM.Apply(
		float64(debugRect.Rect.Max.X),
		float64(debugRect.Rect.Max.Y),
	)
	left := min(x0, x1) + 1
	top := min(y0, y1) + 1
	width := x1 - x0
	if width < 0 {
		width = -width
	}
	height := y1 - y0
	if height < 0 {
		height = -height
	}
	width--
	height--
	if width <= 0 || height <= 0 {
		return
	}
	vector.StrokeRect(
		dst,
		float32(left),
		float32(top),
		float32(width),
		float32(height),
		1,
		debugRect.Color,
		false,
	)
}
