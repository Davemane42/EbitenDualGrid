# EbitenDualGrid

Dual-grid autotiling for Go games. The root package is an engine-neutral,
pure-Go core for logical grids, materials, variants, clipping, `AutoCap`,
`CellOverlay`, and versioned dirty tracking. An Ebiten adapter renders the core
through Ebiten's GPU path, and an optional standard-library image renderer
supports headless previews and exports.

<img src="./example/example.png" alt="Dual-grid tiles rendered in the example editor" width="300px"/>

## Features

- Pure-Go core with no Ebiten imports in `github.com/davemane42/EbitenDualGrid`.
- Ebiten adapter in `github.com/davemane42/EbitenDualGrid/ebiten` preserving
  chunk caching, `DrawTriangles` rendering, and debug borders.
- Optional `*image.RGBA` CPU renderer in
  `github.com/davemane42/EbitenDualGrid/image` for headless previews/tests.
- Square and oversized artwork, including upward and downward overhang.
- Cell overlays, automatic wall caps, and deterministic texture variants.
- Viewport rendering for scrolling cameras.
- Compressed versioned save/load for grid data and material names.

Tested with Ebiten v2.8+.

## Installation

```bash
go get github.com/davemane42/EbitenDualGrid
```

```go
import (
    dualgrid "github.com/davemane42/EbitenDualGrid"
    ebitenrender "github.com/davemane42/EbitenDualGrid/ebiten"
)
```

## Quick start

A tilemap material uses a 4×4 sheet containing the 16 dual-grid shapes. Material
constructors accept standard `image.Image` artwork (`*ebiten.Image` also
implements `image.Image`, but pixel reads are only valid inside the Ebiten game
loop, so prefer standard images when constructing materials during setup).
`Material.Texture` stores a canonical horizontal strip of premultiplied-alpha
`*image.RGBA` slots.

```go
package main

import (
    "image"

    dualgrid "github.com/davemane42/EbitenDualGrid"
    ebitenrender "github.com/davemane42/EbitenDualGrid/ebiten"
    "github.com/hajimehoshi/ebiten/v2"
)

const tileSize = 16

type Game struct {
    grid     *dualgrid.DualGrid
    renderer *ebitenrender.Renderer
}

func newGame(tilemap image.Image) (*Game, error) {
    dg := dualgrid.NewDualGrid(20, 15, tileSize, 0)

    ground, err := dualgrid.NewMaterialFromTilemap(tileSize, tilemap, nil)
    if err != nil {
        return nil, err
    }
    ground.Name = "ground"
    groundType := dg.AddMaterial(ground)

    dg.SetCell(3, 3, groundType)
    dg.MarkRegionDirty(3, 3, 1, 1)
    return &Game{
        grid:     dg,
        renderer: ebitenrender.NewRenderer(dg),
    }, nil
}

func (g *Game) Draw(screen *ebiten.Image) {
    worldView := g.grid.WorldBounds()
    g.renderer.Draw(screen, worldView, nil)
}
```

`SetCell` changes map data but does not refresh rendered content. Call
`MarkRegionDirty` after edits, or `MarkDirty` after bulk changes. Use
`renderer.DrawDebug` with the same viewport and draw options to inspect cell and
chunk boundaries. A renderer is bound to one grid and owns its Ebiten texture and
chunk image caches; call `Close` when replacing a grid or tearing down a scene.

Core queries are available without Ebiten: `WorldBounds`, `ChunkRange`,
`ChunkBounds`, `AppendChunkQuads`, `AppendDebugRects`, and `ChunkVersion`.
Adapters translate the core `Quad`/`DebugRect` output into framework draw calls.

For headless rendering with standard Go images:

```go
import cpurender "github.com/davemane42/EbitenDualGrid/image"

renderer := cpurender.NewRenderer(dg)
rgba := renderer.RenderWorld() // *image.RGBA, 1:1 world pixels
renderer.Draw(dst, worldView)  // composite into an existing *image.RGBA
```

See [example/simple](example/simple/main.go) for a complete program, including
`Update`, `Layout`, image loading, and `ebiten.RunGame`.

## Editor sidecar metadata

The texture editor and CLI write a `.autotile.json` sidecar beside exported
`4×N` sheets. The library defines the shared v1 format and can load it directly
into a runtime material:

```go
import (
    "image/png"
    "os"

    dualgrid "github.com/davemane42/EbitenDualGrid"
)

func loadMaterial(sheetPath, sidecarPath string) (dualgrid.Material, error) {
    sidecar, err := dualgrid.LoadSidecar(sidecarPath)
    if err != nil {
        return dualgrid.Material{}, err
    }
    file, err := os.Open(sheetPath)
    if err != nil {
        return dualgrid.Material{}, err
    }
    defer file.Close()
    sheet, err := png.Decode(file)
    if err != nil {
        return dualgrid.Material{}, err
    }
    return dualgrid.NewMaterialFromSidecar(sidecar, sheet)
}
```

For the common case, `LoadMaterialFromSidecar` loads and validates the sidecar
and decodes the sibling PNG named by `Sidecar.Image`:

```go
material, err := dualgrid.LoadMaterialFromSidecar(sidecarPath, "")
// Or pass an explicit sheet path:
material, err = dualgrid.LoadMaterialFromSidecar(sidecarPath, sheetPath)
```

`Sidecar` and `SidecarVariant` hold the JSON schema (`Version`, `Image`,
geometry, origin, and variant assignments). Helpers include `ParseSidecar`,
`EncodeSidecar`, `LoadSidecar`, `LoadMaterialFromSidecar`, `WriteSidecar`,
`BuildSidecarFromSheet`, `BuildSidecarFromVariants`, and
`NewMaterialFromSidecar`/`Sidecar.NewMaterial`. Variant `name` fields are
optional metadata and do not affect runtime selection. `dualgrid.ParseShape`
resolves stable shape names such as `"right_edge"`.

## Examples

```bash
# Basic materials, variants, and painting
go run ./example/simple

# Interactive editor with camera controls, oversized tiles, and save/load
go run ./example/editor

# Large generated island with camera movement and debug rendering
go run ./example/perlin

# Rendering and allocation benchmark (Ebiten by default)
go run ./example/internal/benchmark

# Headless CPU renderer benchmark
go run ./example/internal/benchmark -renderer cpu

# Quick run with fewer iterations per phase
go run ./example/internal/benchmark -renderer cpu -frames 20
```

The editor provides Dungeon, Forest, and Cave modes in separate files. Cave layers are rock, dirt, rock wall (`rockTallWall3.png`), and void. The editor displays numbered material previews in a bottom-center hotbar with the selected material name directly above it. Preview shapes are configurable per hotbar slot through `hotbarPreviewShapes`; slots default to `Full`, and the Dungeon and Cave tall-wall slots use `TopEdge`. The editor centers its `Action [Key]` control legend at the top. Use number keys for material selection, middle-mouse for panning, and the mouse wheel for zooming. It keeps `W` for the world-grid overlay, `S` for saving, `G` for cell/chunk debug borders, `C` for corner values, and `M` for computed material strips and variants. The editor and Perlin example share the camera package in `example/internal/camera`; Perlin also centers its controls at the top and uses WASD/middle-mouse panning plus wheel zooming.

## More documentation

- [AGENTS.md](AGENTS.md) contains detailed integration rules, material and variant formats, camera coordinates, serialization, and common mistakes.
- [Public API documentation](https://pkg.go.dev/github.com/davemane42/EbitenDualGrid) lists constructors, options, shapes, and lookup helpers.
- [Dual-grid explanation](https://youtu.be/buKQjkad2I0?t=220) introduces the underlying tiling technique.
