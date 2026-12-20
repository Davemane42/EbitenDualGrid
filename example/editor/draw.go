package main

import (
	"fmt"
	"image"
	"image/color"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func (g *Game) Draw(screen *ebiten.Image) {
	screen.Fill(voidColor)
	worldView := g.Camera.WorldView()
	opts := &ebiten.DrawImageOptions{}
	g.Camera.ApplyTransforms(opts, 0, 0)
	g.Renderer.Draw(screen, worldView, opts)

	if showGrid {
		g.Renderer.DrawDebug(screen, worldView, opts)
	}
	if showCorners {
		halfTile := g.DualGrid.TileSize / 2
		co := 2 * float32(g.Camera.Scale)
		for x := range g.DualGrid.WorldGrid.Width + 1 {
			xPos := float64(halfTile + x*g.DualGrid.TileSize)
			for y := range g.DualGrid.WorldGrid.Height + 1 {
				yPos := float64(halfTile + y*g.DualGrid.TileSize)
				sx, sy := g.Camera.WorldToScreen(xPos, yPos)
				tl := g.cellOrDefault(x-1, y-1)
				tr := g.cellOrDefault(x, y-1)
				bl := g.cellOrDefault(x-1, y)
				br := g.cellOrDefault(x, y)

				vector.DrawFilledCircle(screen, float32(sx)-co, float32(sy)-co, 1, materialsColors[tl], false)
				vector.DrawFilledCircle(screen, float32(sx)+co, float32(sy)-co, 1, materialsColors[tr], false)
				vector.DrawFilledCircle(screen, float32(sx)-co, float32(sy)+co, 1, materialsColors[bl], false)
				vector.DrawFilledCircle(screen, float32(sx)+co, float32(sy)+co, 1, materialsColors[br], false)
			}
		}
	}

	if showWorldGrid {
		g.drawWorldGrid(screen)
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
			if mat.Texture == nil {
				continue
			}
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
				screen.DrawImage(g.slotImage(mat, x), opts)
			}
			yPos += mat.Height + 1
		}
	}

	g.drawHotbar(screen)

	controls := fmt.Sprintf(
		"%s  Mode [Tab]  Pan [MMB]  Zoom [Wheel]  Material [1-9]",
		currentMode.GetName(),
	)
	drawCenteredText(screen, controls, 8)
	drawCenteredText(screen, "Reset [R]  Save [S]  Load [L]  Grid [G]  World [W]  Corners [C]  Materials [M]", 20)
}

func (g *Game) cellOrDefault(x, y int) dualgrid.TileType {
	if g.DualGrid.InBounds(x, y) {
		return g.DualGrid.GetCell(x, y)
	}
	return g.DualGrid.DefaultMaterial
}

func (g *Game) slotImage(material dualgrid.Material, slot int) *ebiten.Image {
	if material.Texture == nil {
		return nil
	}
	x := slot * material.Width
	texture := g.Renderer.Texture(material.Texture)
	return texture.SubImage(image.Rect(
		x,
		0,
		x+material.Width,
		material.Height,
	)).(*ebiten.Image)
}

func drawCenteredText(screen *ebiten.Image, text string, y int) {
	x := max(0, (screen.Bounds().Dx()-len(text)*6)/2)
	ebitenutil.DebugPrintAt(screen, text, x, y)
}

func hotbarPreviewShape(slot int) dualgrid.Shape {
	if shape, ok := hotbarPreviewShapes[slot]; ok {
		return shape
	}
	return dualgrid.Full
}

func (g *Game) drawHotbar(screen *ebiten.Image) {
	barWidth := len(g.DualGrid.Layers) * hotbarSlotWidth
	left := (screen.Bounds().Dx() - barWidth) / 2
	top := screen.Bounds().Dy() - hotbarSlotHeight - hotbarBottomGap
	opts := &ebiten.DrawImageOptions{}
	for i, material := range g.DualGrid.Layers {
		x := left + i*hotbarSlotWidth
		borderColor := color.RGBA{R: 100, G: 100, B: 110, A: 255}
		if i == selectedMaterial {
			borderColor = color.RGBA{R: 255, G: 255, B: 255, A: 255}
		}
		vector.DrawFilledRect(
			screen,
			float32(x),
			float32(top),
			hotbarSlotWidth,
			hotbarSlotHeight,
			color.RGBA{R: 12, G: 12, B: 18, A: 220},
			false,
		)
		vector.StrokeRect(
			screen,
			float32(x),
			float32(top),
			hotbarSlotWidth,
			hotbarSlotHeight,
			1,
			borderColor,
			false,
		)

		preview := g.slotImage(material, int(hotbarPreviewShape(i)))
		if preview == nil {
			continue
		}
		scale := min(
			float64(hotbarPreviewSize)/float64(material.Width),
			float64(hotbarPreviewSize)/float64(material.Height),
		)
		previewWidth := float64(material.Width) * scale
		previewHeight := float64(material.Height) * scale
		previewX := float64(x) + (hotbarSlotWidth-previewWidth)/2
		previewY := float64(top+14) + (hotbarPreviewSize-previewHeight)/2
		opts.GeoM.Reset()
		opts.GeoM.Scale(scale, scale)
		opts.GeoM.Translate(previewX, previewY)
		screen.DrawImage(preview, opts)
		ebitenutil.DebugPrintAt(screen, fmt.Sprintf("%d", i+1), x+4, top+2)
	}
	drawCenteredText(screen, g.DualGrid.Layers[selectedMaterial].Name, top-14)
}

func (g *Game) drawWorldGrid(screen *ebiten.Image) {
	ts := g.DualGrid.TileSize
	halfTile := ts / 2
	gridColor := color.RGBA{R: 255, G: 255, B: 255, A: 96}
	for x := range g.DualGrid.WorldGrid.Width + 1 {
		xPos := float64(halfTile + x*ts)
		x1, y1 := g.Camera.WorldToScreen(xPos, float64(halfTile))
		x2, y2 := g.Camera.WorldToScreen(xPos, float64(g.DualGrid.WorldGrid.Height*ts+halfTile))
		vector.StrokeLine(
			screen,
			float32(x1),
			float32(y1),
			float32(x2),
			float32(y2),
			1,
			gridColor,
			false,
		)
	}
	for y := range g.DualGrid.WorldGrid.Height + 1 {
		yPos := float64(halfTile + y*ts)
		x1, y1 := g.Camera.WorldToScreen(float64(halfTile), yPos)
		x2, y2 := g.Camera.WorldToScreen(float64(g.DualGrid.WorldGrid.Width*ts+halfTile), yPos)
		vector.StrokeLine(
			screen,
			float32(x1),
			float32(y1),
			float32(x2),
			float32(y2),
			1,
			gridColor,
			false,
		)
	}
}
