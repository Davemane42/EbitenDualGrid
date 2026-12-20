package main

import "testing"

func TestLayoutUsesOutsideSize(t *testing.T) {
	game := &game{}
	width, height := game.Layout(1234, 777)
	if width != 1234 || height != 777 {
		t.Fatalf("layout size = (%d,%d), want (1234,777)", width, height)
	}
	if game.camera.Width != 1234 || game.camera.Height != 777 {
		t.Fatalf(
			"camera viewport = (%d,%d), want (1234,777)",
			game.camera.Width,
			game.camera.Height,
		)
	}
}
