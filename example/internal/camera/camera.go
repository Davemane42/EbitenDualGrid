// Package camera provides the shared pan-and-zoom camera used by the examples.
package camera

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	minScale = 0.08
	maxScale = 4.0
	zoomStep = 1.15
)

// Camera maps world-pixel coordinates to a scaled screen viewport.
type Camera struct {
	X, Y          float64
	Scale         float64
	Width, Height int
	WASD          bool
	ClampToWorld  bool
	worldWidth    float64
	worldHeight   float64
	dragX, dragY  int
}

// New returns a camera with the given scale and screen-pixel viewport.
func New(scale float64, width, height int) Camera {
	return Camera{
		Scale:  scale,
		Width:  width,
		Height: height,
	}
}

// SetWorldSize sets the world-pixel bounds used to keep the viewport in the map.
func (c *Camera) SetWorldSize(width, height int) {
	c.worldWidth = float64(width)
	c.worldHeight = float64(height)
}

// Update handles middle-mouse panning, mouse-wheel zooming, and optional WASD
// panning and world clamping.
func (c *Camera) Update() {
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

	if c.WASD {
		pan := 700.0 / 60
		if ebiten.IsKeyPressed(ebiten.KeyA) {
			c.X -= pan
		}
		if ebiten.IsKeyPressed(ebiten.KeyD) {
			c.X += pan
		}
		if ebiten.IsKeyPressed(ebiten.KeyW) {
			c.Y -= pan
		}
		if ebiten.IsKeyPressed(ebiten.KeyS) {
			c.Y += pan
		}
	}

	_, wheelY := ebiten.Wheel()
	if wheelY != 0 {
		c.SetScale(c.Scale * math.Pow(zoomStep, wheelY))
	}
	if c.ClampToWorld {
		c.clamp()
	}
}

// LookAt centers the camera on a world-pixel position.
func (c *Camera) LookAt(worldX, worldY float64) {
	c.X = worldX * c.Scale
	c.Y = worldY * c.Scale
}

// SetScale changes zoom while preserving the world position at the screen center.
func (c *Camera) SetScale(newScale float64) {
	worldX, worldY := c.X/c.Scale, c.Y/c.Scale
	c.Scale = max(minScale, min(maxScale, newScale))
	c.X = worldX * c.Scale
	c.Y = worldY * c.Scale
}

// ScreenToWorld converts a screen pixel to a world-pixel coordinate.
func (c Camera) ScreenToWorld(screenX, screenY int) (worldX, worldY float64) {
	worldX = (float64(screenX-c.Width/2) + c.X) / c.Scale
	worldY = (float64(screenY-c.Height/2) + c.Y) / c.Scale
	return worldX, worldY
}

// WorldToScreen converts a world-pixel coordinate to a screen pixel.
func (c Camera) WorldToScreen(worldX, worldY float64) (screenX, screenY int) {
	screenX = int((worldX-c.X/c.Scale)*c.Scale + float64(c.Width/2))
	screenY = int((worldY-c.Y/c.Scale)*c.Scale + float64(c.Height/2))
	return screenX, screenY
}

// WorldView returns the world-pixel rectangle visible through the viewport.
func (c Camera) WorldView() image.Rectangle {
	left, top := c.ScreenToWorld(0, 0)
	right, bottom := c.ScreenToWorld(c.Width, c.Height)
	return image.Rect(
		int(math.Floor(left)),
		int(math.Floor(top)),
		int(math.Ceil(right)),
		int(math.Ceil(bottom)),
	)
}

// ApplyTransforms applies the world-to-screen transform to opts.
func (c Camera) ApplyTransforms(opts *ebiten.DrawImageOptions, worldX, worldY float64) {
	opts.GeoM.Translate(worldX-c.X/c.Scale, worldY-c.Y/c.Scale)
	opts.GeoM.Scale(c.Scale, c.Scale)
	opts.GeoM.Translate(float64(c.Width)/2, float64(c.Height)/2)
}

func (c *Camera) clamp() {
	centerX := c.X / c.Scale
	centerY := c.Y / c.Scale
	halfViewWidth := float64(c.Width) / 2 / c.Scale
	halfViewHeight := float64(c.Height) / 2 / c.Scale
	if halfViewWidth*2 >= c.worldWidth {
		centerX = c.worldWidth / 2
	} else {
		centerX = max(halfViewWidth, min(c.worldWidth-halfViewWidth, centerX))
	}
	if halfViewHeight*2 >= c.worldHeight {
		centerY = c.worldHeight / 2
	} else {
		centerY = max(halfViewHeight, min(c.worldHeight-halfViewHeight, centerY))
	}
	c.X = centerX * c.Scale
	c.Y = centerY * c.Scale
}
