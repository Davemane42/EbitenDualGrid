package camera

import (
	"fmt"
	"image"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestCoordinateConversion(t *testing.T) {
	cam := New(2, 100, 80)
	cam.LookAt(100, 80)

	if got := cam.WorldView(); got != image.Rect(75, 60, 125, 100) {
		t.Fatalf("WorldView() = %v, want (75,60)-(125,100)", got)
	}
	if x, y := cam.WorldToScreen(100, 80); x != 50 || y != 40 {
		t.Fatalf("WorldToScreen(center) = (%d,%d), want (50,40)", x, y)
	}
	for _, point := range []image.Point{image.Pt(0, 0), image.Pt(50, 40), image.Pt(99, 79)} {
		worldX, worldY := cam.ScreenToWorld(point.X, point.Y)
		x, y := cam.WorldToScreen(worldX, worldY)
		if x != point.X || y != point.Y {
			t.Errorf("screen point %v round trip = (%d,%d)", point, x, y)
		}
	}
}

func TestSetScale(t *testing.T) {
	cam := New(1, 100, 80)
	cam.LookAt(100, 80)

	cam.SetScale(20)
	if cam.Scale != maxScale {
		t.Fatalf("maximum scale = %g, want %g", cam.Scale, maxScale)
	}
	assertWorldCenter(t, cam, 100, 80)

	cam.SetScale(0)
	if cam.Scale != minScale {
		t.Fatalf("minimum scale = %g, want %g", cam.Scale, minScale)
	}
	assertWorldCenter(t, cam, 100, 80)
}

func TestClamp(t *testing.T) {
	tests := []struct {
		name        string
		width       int
		height      int
		worldWidth  int
		worldHeight int
		lookX       float64
		lookY       float64
		wantCenterX float64
		wantCenterY float64
	}{
		{
			name:        "top left",
			width:       100,
			height:      80,
			worldWidth:  500,
			worldHeight: 400,
			lookX:       -10,
			lookY:       -10,
			wantCenterX: 50,
			wantCenterY: 40,
		},
		{
			name:        "bottom right",
			width:       100,
			height:      80,
			worldWidth:  500,
			worldHeight: 400,
			lookX:       1000,
			lookY:       1000,
			wantCenterX: 450,
			wantCenterY: 360,
		},
		{
			name:        "viewport larger than world",
			width:       600,
			height:      500,
			worldWidth:  500,
			worldHeight: 400,
			lookX:       0,
			lookY:       0,
			wantCenterX: 250,
			wantCenterY: 200,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cam := New(1, tt.width, tt.height)
			cam.SetWorldSize(tt.worldWidth, tt.worldHeight)
			cam.LookAt(tt.lookX, tt.lookY)
			cam.clamp()
			assertWorldCenter(t, cam, tt.wantCenterX, tt.wantCenterY)
		})
	}
}

type cameraControlsGame struct {
	camera Camera
	err    error
}

func (g *cameraControlsGame) Update() error {
	g.camera.LookAt(-100, -100)
	g.camera.Update()
	if got := g.camera.X / g.camera.Scale; got != -100 {
		g.err = fmt.Errorf("unclamped camera center = %g, want -100", got)
	}
	g.camera.ClampToWorld = true
	g.camera.Update()
	if got := g.camera.X / g.camera.Scale; got != 50 && g.err == nil {
		g.err = fmt.Errorf("clamped camera center = %g, want 50", got)
	}
	return ebiten.Termination
}

func (g *cameraControlsGame) Draw(*ebiten.Image)         {}
func (g *cameraControlsGame) Layout(_, _ int) (int, int) { return 100, 80 }

func TestUpdateClampingControl(t *testing.T) {
	cam := New(1, 100, 80)
	cam.SetWorldSize(272, 272)
	game := &cameraControlsGame{camera: cam}
	if err := ebiten.RunGame(game); err != nil {
		t.Fatal(err)
	}
	if game.err != nil {
		t.Fatal(game.err)
	}
}

func assertWorldCenter(t *testing.T, cam Camera, wantX, wantY float64) {
	t.Helper()
	gotX := cam.X / cam.Scale
	gotY := cam.Y / cam.Scale
	if math.Abs(gotX-wantX) > 1e-9 || math.Abs(gotY-wantY) > 1e-9 {
		t.Fatalf("world center = (%g,%g), want (%g,%g)", gotX, gotY, wantX, wantY)
	}
}
