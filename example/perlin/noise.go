package main

import (
	"math"
	"math/rand"
)

type perlinNoise struct {
	permutation [512]int
}

func newPerlinNoise(seed int64) *perlinNoise {
	rng := rand.New(rand.NewSource(seed))
	permutation := make([]int, 256)
	for i := range permutation {
		permutation[i] = i
	}
	rng.Shuffle(len(permutation), func(i, j int) {
		permutation[i], permutation[j] = permutation[j], permutation[i]
	})

	noise := &perlinNoise{}
	for i, value := range permutation {
		noise.permutation[i] = value
		noise.permutation[i+256] = value
	}
	return noise
}

func (n *perlinNoise) octaves(x, y float64, count int) float64 {
	if count <= 0 {
		return 0
	}
	var total float64
	var amplitudeSum float64
	amplitude := 1.0
	for range count {
		total += n.noise(x, y) * amplitude
		amplitudeSum += amplitude
		x *= 2
		y *= 2
		amplitude *= 0.5
	}
	return total / amplitudeSum
}

func (n *perlinNoise) noise(x, y float64) float64 {
	floorX := math.Floor(x)
	floorY := math.Floor(y)
	gridX := int(floorX) & 255
	gridY := int(floorY) & 255
	localX := x - floorX
	localY := y - floorY
	u := fade(localX)
	v := fade(localY)

	aa := n.permutation[n.permutation[gridX]+gridY]
	ab := n.permutation[n.permutation[gridX]+gridY+1]
	ba := n.permutation[n.permutation[gridX+1]+gridY]
	bb := n.permutation[n.permutation[gridX+1]+gridY+1]

	x1 := lerp(grad(aa, localX, localY), grad(ba, localX-1, localY), u)
	x2 := lerp(grad(ab, localX, localY-1), grad(bb, localX-1, localY-1), u)
	return lerp(x1, x2, v)
}

func fade(t float64) float64 {
	return t * t * t * (t*(t*6-15) + 10)
}

func lerp(a, b, t float64) float64 {
	return a + t*(b-a)
}

func grad(hash int, x, y float64) float64 {
	switch hash & 7 {
	case 0:
		return x + y
	case 1:
		return -x + y
	case 2:
		return x - y
	case 3:
		return -x - y
	case 4:
		return x
	case 5:
		return -x
	case 6:
		return y
	default:
		return -y
	}
}
