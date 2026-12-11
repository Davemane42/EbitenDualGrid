package main

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type camera struct {
	X, Y          float64
	Scale         float64
	Width, Height int
	dragX, dragY  int
}

func newCamera(scale float64, width, height int) camera {
	return camera{
		Scale:  scale,
		Width:  width,
		Height: height,
	}
}

func (c *camera) Update() {
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle) {
		c.dragX, c.dragY = ebiten.CursorPosition()
	}
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonMiddle) {
		newX, newY := ebiten.CursorPosition()
		if newX != c.dragX || newY != c.dragY {
			c.X -= float64(newX - c.dragX)
			c.Y -= float64(newY - c.dragY)
		}
		c.dragX, c.dragY = newX, newY
	}

	pan := 700.0 / 60
	if ebiten.IsKeyPressed(ebiten.KeyA) || ebiten.IsKeyPressed(ebiten.KeyArrowLeft) {
		c.X -= pan
	}
	if ebiten.IsKeyPressed(ebiten.KeyD) || ebiten.IsKeyPressed(ebiten.KeyArrowRight) {
		c.X += pan
	}
	if ebiten.IsKeyPressed(ebiten.KeyW) || ebiten.IsKeyPressed(ebiten.KeyArrowUp) {
		c.Y -= pan
	}
	if ebiten.IsKeyPressed(ebiten.KeyS) || ebiten.IsKeyPressed(ebiten.KeyArrowDown) {
		c.Y += pan
	}

	_, wheelY := ebiten.Wheel()
	if wheelY != 0 {
		c.SetScale(c.Scale * math.Pow(1.15, wheelY))
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyPageUp) {
		c.SetScale(c.Scale * 1.15)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyPageDown) {
		c.SetScale(c.Scale / 1.15)
	}
	c.clamp()
}

func (c *camera) LookAt(worldX, worldY float64) {
	c.X = worldX * c.Scale
	c.Y = worldY * c.Scale
}

func (c *camera) SetScale(newScale float64) {
	worldX, worldY := c.X/c.Scale, c.Y/c.Scale
	c.Scale = max(0.08, min(4, newScale))
	c.X = worldX * c.Scale
	c.Y = worldY * c.Scale
}

func (c camera) ScreenToWorld(screenX, screenY int) (worldX, worldY float64) {
	worldX = (float64(screenX-c.Width/2) + c.X) / c.Scale
	worldY = (float64(screenY-c.Height/2) + c.Y) / c.Scale
	return worldX, worldY
}

func (c camera) worldView() image.Rectangle {
	left, top := c.ScreenToWorld(0, 0)
	right, bottom := c.ScreenToWorld(c.Width, c.Height)
	return image.Rect(
		int(math.Floor(left)),
		int(math.Floor(top)),
		int(math.Ceil(right)),
		int(math.Ceil(bottom)),
	)
}

func (c camera) ApplyTransforms(opts *ebiten.DrawImageOptions, worldX, worldY float64) {
	opts.GeoM.Translate(worldX-c.X/c.Scale, worldY-c.Y/c.Scale)
	opts.GeoM.Scale(c.Scale, c.Scale)
	opts.GeoM.Translate(float64(c.Width)/2, float64(c.Height)/2)
}

func (c *camera) clamp() {
	worldPixelWidth := float64(worldWidth * tileSize)
	worldPixelHeight := float64(worldHeight * tileSize)
	centerX := c.X / c.Scale
	centerY := c.Y / c.Scale
	halfViewWidth := float64(c.Width) / 2 / c.Scale
	halfViewHeight := float64(c.Height) / 2 / c.Scale
	if halfViewWidth*2 >= worldPixelWidth {
		centerX = worldPixelWidth / 2
	} else {
		centerX = max(halfViewWidth, min(worldPixelWidth-halfViewWidth, centerX))
	}
	if halfViewHeight*2 >= worldPixelHeight {
		centerY = worldPixelHeight / 2
	} else {
		centerY = max(halfViewHeight, min(worldPixelHeight-halfViewHeight, centerY))
	}
	c.X = centerX * c.Scale
	c.Y = centerY * c.Scale
}
