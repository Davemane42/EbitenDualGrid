# EbitenDualGrid

Dual-grid autotiling for Go games built with [Ebiten](https://ebitengine.org/). It turns a grid of logical cells into connected terrain, walls, and other tile-based artwork without requiring a sprite for every large-grid tile combination.

<img src="./example/example.png" alt="Dual-grid tiles rendered in the example editor" width="300px"/>

## Features

- Odd shaped tile support (usefull for tall wall)
- Viewport rendering for scrolling cameras.
- Versioned save/load for grid data and material names.

Tested with Ebiten v2.8+.

## Installation

```bash
go get github.com/davemane42/EbitenDualGrid
```

```go
import dualgrid "github.com/davemane42/EbitenDualGrid"
```

## Quick start

A tilemap material uses a 4×4 sheet containing the 16 dual-grid shapes. This example accepts that sheet as `tilemap`, creates one ground layer, and edits a cell:

```go
package main

import (
    "image"

    dualgrid "github.com/davemane42/EbitenDualGrid"
    "github.com/hajimehoshi/ebiten/v2"
)

const tileSize = 16

type Game struct {
    grid dualgrid.DualGrid
}

func newGame(tilemap *ebiten.Image) (*Game, error) {
    dg := dualgrid.NewDualGrid(20, 15, tileSize, 0)

    ground, err := dualgrid.NewMaterialFromTilemap(tileSize, tilemap, nil)
    if err != nil {
        return nil, err
    }
    ground.Name = "ground"
    groundType := dg.AddMaterial(ground)

    dg.SetCell(3, 3, groundType)
    dg.MarkRegionDirty(3, 3, 1, 1)
    return &Game{grid: dg}, nil
}

func (g *Game) Draw(screen *ebiten.Image) {
    width := (g.grid.WorldGrid.Width + 1) * g.grid.TileSize
    height := (g.grid.WorldGrid.Height + 1) * g.grid.TileSize
    g.grid.DrawTo(screen, image.Rect(0, 0, width, height), nil)
}
```

`SetCell` changes map data but does not refresh the rendered image. Call `MarkRegionDirty` after edits, or `MarkDirty` after bulk changes. Use `DrawDebugTo` with the same viewport and draw options to inspect cell and chunk boundaries.

See [example/simple](example/simple/main.go) for a complete program, including `Update`, `Layout`, image loading, and `ebiten.RunGame`.

## Examples

```bash
# Basic materials, variants, and painting
go run ./example/simple

# Interactive editor with camera controls, oversized tiles, and save/load
go run ./example/editor

# Large generated island with camera movement and debug rendering
go run ./example/perlin

# Rendering and allocation benchmark
go run ./example/benchmark
```

## More documentation

- [AGENTS.md](AGENTS.md) contains detailed integration rules, material and variant formats, camera coordinates, serialization, and common mistakes.
- [Public API documentation](https://pkg.go.dev/github.com/davemane42/EbitenDualGrid) lists constructors, options, shapes, and lookup helpers.
- [Dual-grid explanation](https://youtu.be/buKQjkad2I0?t=220) introduces the underlying tiling technique.
