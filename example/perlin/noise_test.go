package main

import "testing"

func TestPerlinNoiseDeterministic(t *testing.T) {
	first := newPerlinNoise(noiseSeed)
	second := newPerlinNoise(noiseSeed)
	for _, point := range [][2]float64{{0, 0}, {12.34, 56.78}, {1023.5, 17.25}} {
		got := first.octaves(point[0], point[1], noiseOctaves)
		expected := second.octaves(point[0], point[1], noiseOctaves)
		if got != expected {
			t.Fatalf("noise at %v = %v, want %v", point, got, expected)
		}
		if got < -1 || got > 1 {
			t.Fatalf("noise at %v = %v, want [-1, 1]", point, got)
		}
	}
}

func TestIslandEdgesAreWater(t *testing.T) {
	noise := newPerlinNoise(noiseSeed)
	for i := range worldWidth {
		points := [][2]int{
			{i, 0},
			{i, worldHeight - 1},
			{0, i},
			{worldWidth - 1, i},
		}
		for _, point := range points {
			material := materialForHeight(islandHeight(noise, point[0], point[1]))
			if material != materialWater {
				t.Fatalf("island edge at %v is %s, want water", point, biomes[material].name)
			}
		}
	}
}

func TestGeneratedTerrainUsesAllBiomes(t *testing.T) {
	noise := newPerlinNoise(noiseSeed)
	seen := make([]bool, len(biomes))
	for x := 0; x < worldWidth; x += 4 {
		for y := 0; y < worldHeight; y += 4 {
			seen[materialForHeight(islandHeight(noise, x, y))] = true
		}
	}
	for material, present := range seen {
		if !present {
			t.Errorf("generated terrain does not contain %s", biomes[material].name)
		}
	}
}
