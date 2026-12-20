# EbitenDualGrid integration guide

Guidance for AI agents writing Go code that imports this library. For a short
overview, see [README.md](README.md). Check the declarations in `dualGrid.go`,
`material.go`, `material_image.go`, `render_plan.go`, `debug.go`,
`serialization.go`, `sidecar.go`, `variant.go`, and the adapter packages
`ebiten/` and `image/` when the API changes.

## Requirements

- Module: `github.com/davemane42/EbitenDualGrid`
- Go: 1.24.1 or later, matching `go.mod`.
- The root package `dualgrid` is pure Go and has no Ebiten dependency.
- The Ebiten adapter lives at `github.com/davemane42/EbitenDualGrid/ebiten`
  (package `ebitenrender`) and is tested with Ebiten v2.8+.
- Use a positive logical tile size; material source cells must also have positive dimensions.
- Material constructors accept standard `image.Image` artwork and masks.
  `Material.Texture` is a canonical premultiplied-alpha `*image.RGBA` strip.

```go
import (
    dualgrid "github.com/davemane42/EbitenDualGrid"
    ebitenrender "github.com/davemane42/EbitenDualGrid/ebiten"
)
```

Construct grids and materials during setup, before `ebiten.RunGame`. Perform
gameplay edits from `Update`, and call `renderer.Draw` or
`renderer.DrawDebug` from `Draw`. For automated tests that read rendered pixels,
follow `ebiten/renderer_test.go` and run rendering checks through `ebiten.RunGame`.
For headless work, use `github.com/davemane42/EbitenDualGrid/image` with a plain
`*image.RGBA` destination.

## Core model

- `DualGrid.WorldGrid` contains logical cells. Cell coordinates are integer `(x, y)` positions, not pixels.
- `TileType` is a material layer index. `AddMaterial` returns the index; lower indices render below higher indices.
- `Material.CellOverlay` skips canonical dual-grid shapes and draws the `Full` slot over each logical cell of that type, covering lower-layer overhang inside the cell. The default material also covers the outer world margins. Overlays use the material's origin and overhang geometry, and select deterministically from `Full` variants.
- `Material.AutoCap` extends north-facing wall caps into higher layers above and trims isolated south-facing segments without changing logical cells. Higher overlays use the same adjusted cells.
- `DefaultMaterial` fills the initial grid and supplies corner values outside the grid. It should identify an added layer before rendering.
- `AddMaterial` stores a normalized material: unset `Width`/`Height` default to the logical tile size, and an unset origin defaults to bottom-center. Core render queries also fill those defaults for layers assigned directly to `Layers`.
- `Grid.Cells` is column-major: index `(x, y)` as `x*Grid.Height + y`.
- The rendered world size is `(Width+1)*TileSize` by `(Height+1)*TileSize` pixels.
- `SetCell` and `GetCell` do not check bounds. Use `InBounds` for coordinates derived from input.

## Texture and material contract

- `Material.Texture` is a horizontal strip of `Width` × `Height` slots in
  premultiplied RGBA (`*image.RGBA`). Slots `0..15` are canonical shapes in
  `Shape` bitmask order; variant slots follow. Slot `n` starts at
  `x = n*Material.Width`.
- Constructors convert source artwork and masks to premultiplied RGBA. Mask
  multiplication uses deterministic integer scaling per premultiplied channel:
  `channel * mask / 255`. Do not switch to straight-alpha multiplication.
- `ToPremultipliedRGBA`, `ToUnpremultipliedNRGBA`, and `MultiplyMaskChannel`
  expose the canonical image conversion helpers for shared tools and editor
  code. Unpremultiply only at PNG/UI boundaries.
- Reading `*ebiten.Image` pixels through `image.Image` requires the Ebiten game
  loop. Prefer standard images for materials built during package setup; keep
  Ebiten images for actual GPU drawing or upload through `Renderer.Texture`.

## Construct a grid

The tilemap argument is a 4×4 canonical shape sheet (or 4×N with variants). Pass
`nil` when no variants are needed.

```go
func newGroundGrid(tilemap image.Image) (*dualgrid.DualGrid, error) {
    dg := dualgrid.NewDualGrid(100, 100, 16, 0)

    ground, err := dualgrid.NewMaterialFromTilemap(16, tilemap, nil)
    if err != nil {
        return nil, err
    }
    ground.Name = "ground"
    groundType := dg.AddMaterial(ground)

    dg.SetCell(10, 10, groundType)
    dg.MarkRegionDirty(10, 10, 1, 1)
    return dg, nil
}
```

`NewDualGrid` returns `*DualGrid`, matching `Unmarshal`. Set `Material.Name` before `AddMaterial` to enable name lookups. Adding another material with the same nonempty name replaces that layer and returns its existing index. Relevant helpers are `GetMaterialType` and `GetMaterial`; `Layers` lists layers in rendering order.

## Choose a material constructor

- `NewMaterialFromTilemap(tileSize, sheet, variants, options...)`: copies the 16 canonical cells from an already assembled tilemap.
- `NewMaterialFromMask(tileSize, texture, mask, variants, options...)`: stamps the canonical shapes from one texture using a mask sheet.

With default geometry, a tilemap or mask has four columns and at least four rows of `tileSize`-square cells. Extra rows are allowed for variants. Sheet width must be exactly four cell widths, and sheet height must be a multiple of cell height. A mask constructor's base texture must be exactly one cell wide and high.

Use `SourceCell` and `ShapeFromSourceCell` to translate between canonical shapes and source cells instead of duplicating the ordering. Shapes have `Mask...` constants and shorter aliases such as `RightEdge`, `InnerTL`, and `Full`.

Constructor errors can be checked with `errors.Is` and `ErrTilemapDimension`, `ErrTextureDimension`, or `ErrMaskDimension`. Invalid variant shapes and source coordinates also return errors.

## Add variants

`VariantRows` is convenient when alternate cells occupy complete or partial rows:

```go
variants := dualgrid.VariantRows{
    4: {dualgrid.RightEdge, dualgrid.BottomEdge, dualgrid.TopEdge, dualgrid.LeftEdge},
}
material, err := dualgrid.NewMaterialFromMask(
    16,
    texture,
    mask,
    variants,
)
```

The accepted `VariantSource` forms are:

- `Variants`: explicit `{Shape, Col, Row}` entries in declaration order.
- `VariantRows`: rows in ascending numeric order, then cells from left to right.
- `VariantMap`: flat source indices in shape order; `Col = index%4` and `Row = index/4`.

Variants are selected deterministically from world position. `Material.VariantMap` in a constructed material contains generated output slots, not the original source coordinates; do not treat it as the input layout.

## Editor sidecar v1

The editor/CLI exports a `.autotile.json` sidecar beside generated `4×N` sheets.
The root package owns the schema and helpers:

```go
type SidecarVariant struct {
    Name  string `json:"name,omitempty"`
    Shape string `json:"shape"`
    Col   int    `json:"col"`
    Row   int    `json:"row"`
}

type Sidecar struct {
    Version    int              `json:"version"` // SidecarVersion == 1
    Image      string           `json:"image"`
    TileSize   int              `json:"tileSize"`
    CellWidth  int              `json:"cellWidth"`
    CellHeight int              `json:"cellHeight"`
    OriginX    int              `json:"originX"`
    OriginY    int              `json:"originY"`
    Variants   []SidecarVariant `json:"variants"`
}
```

- `ParseSidecar`/`EncodeSidecar` convert JSON bytes; `LoadSidecar`/`WriteSidecar`
  read/write files. `LoadSidecar` validates the sidecar version, geometry, and
  variants; `Sidecar.Validate` exposes the same check.
- `LoadMaterialFromSidecar(sidecarPath, sheetPath)` is the file-based
  convenience path. An empty `sheetPath` resolves `Sidecar.Image` relative to
  the sidecar directory and decodes it as PNG.
- `BuildSidecarFromSheet` derives variants from sheet rows 4+ (row-major, `none`
  omitted); `BuildSidecarFromVariants` normalizes explicit assignments (trimmed
  names, row-major sorting, duplicate/invalid entry errors).
- `NewMaterialFromSidecar(sidecar, sheet)` / `Sidecar.NewMaterial(sheet)` build
  the runtime `Material` from the sidecar geometry/variants and the decoded
  `4×N` sheet. The sheet must be the PNG referenced by `Sidecar.Image`.
- `Name` is optional metadata (editor variant label) and is ignored for runtime
  selection. `dualgrid.ParseShape(name)` is the inverse of `Shape.String()`.

## Oversized artwork and origins

Use `WithCellSize` for artwork whose source cells differ from the logical grid size:

```go
wall, err := dualgrid.NewMaterialFromTilemap(
    16,
    wallSheet, // 64×128: a 4×4 sheet of 16×32 cells
    nil,
    dualgrid.WithCellSize(16, 32),
)
```

Rules:

- Cell width and height must be positive.
- The default origin is the source cell's bottom-center, anchored to the logical dual cell's bottom-center. Tall art therefore extends upward.
- `WithOrigin(x, y)` selects another source pixel as the anchor.
- Artwork must fit within the logical cell horizontally. Side overhang is rejected.
- `OriginY` must be non-negative. Artwork may extend above or below the logical cell; chunk rendering accounts for both directions.
- Options run in order. `WithCellSize` resets the origin, so apply `WithOrigin` afterward when customizing both.
- Mask constructors use the same cell size for the base texture, mask, and variants.

## Edit and invalidate

`SetCell`, `FillRect`, `OutlineRect`, and direct writes to `WorldGrid.Cells` do not invalidate rendered content automatically.

```go
if dg.InBounds(x, y) {
    dg.SetCell(x, y, materialType)
    dg.MarkRegionDirty(x, y, 1, 1)
}

dg.WorldGrid.FillRect(4, 4, 8, 8, materialType)
dg.MarkRegionDirty(4, 4, 8, 8)
```

`MarkRegionDirty` arguments are logical tile coordinates and dimensions, not world pixels. Use `MarkDirty` after bulk changes that are easier to invalidate as a whole, including replacing `WorldGrid` or changing `DefaultMaterial`. `AddMaterial` performs its own invalidation.

Invalidation updates monotonic `ChunkVersion` values in core state instead of
mutating adapter caches. Multiple renderers sharing a grid therefore see the
same dirty versions independently and rebuild only the chunks whose version
changed.

## Render with Ebiten

Create one `Renderer` per grid/map and retain it alongside the grid. Create it
after materials are added (or add materials before drawing; renderer texture
caches refresh on draw). Call from `Draw`:

```go
renderer := ebitenrender.NewRenderer(dg)

func (g *Game) Draw(screen *ebiten.Image) {
    worldView := image.Rect(viewLeft, viewTop, viewRight, viewBottom)

    var opts ebiten.DrawImageOptions
    opts.GeoM.Translate(-float64(viewLeft), -float64(viewTop))
    g.renderer.Draw(screen, worldView, &opts)
}
```

`worldView` is a world-pixel rectangle before applying `opts`; it is not a screen rectangle. `opts` transforms world coordinates into destination coordinates. A nil `opts` uses the identity transform. Artwork is clipped to the rendered world bounds. `Draw` does not clear the destination, so clear or fill the screen as needed.

The editor and Perlin example share `example/internal/camera`, which provides coordinate conversion, viewport calculation, panning, zoom limits, and optional `WASD` panning and `ClampToWorld` behavior. Both use middle-mouse panning and mouse-wheel zooming. Perlin enables WASD panning and world clamping; the editor leaves both disabled so its debug/save keys and small-map panning work independently.

Convert cursor positions to world coordinates before deriving logical cell coordinates. The editor uses this mapping for the dual-grid corner positions:

```go
worldX, worldY := camera.ScreenToWorld(ebiten.CursorPosition())
tileX := (int(worldX) - dg.TileSize/2) / dg.TileSize
tileY := (int(worldY) - dg.TileSize/2) / dg.TileSize
```

Draw the debug overlay after the normal render with the same arguments:

```go
g.renderer.Draw(screen, worldView, &opts)
g.renderer.DrawDebug(screen, worldView, &opts)
```

The overlay does not invalidate rendered content. Views containing more than 16,384 logical cells show chunk borders without individual cell borders.

Renderer lifecycle:

- `Renderer` owns Ebiten texture uploads, chunk image caches/pools, and vertex
  buffers. Do not share a renderer between grids; create a new one when
  replacing the grid, and call `Close` when tearing down a map/scene.
- `Renderer.Texture` exposes the cached Ebiten image for a canonical
  `Material.Texture` when UI previews or tools need to draw a slot directly.
- Do not use renderer resources after their Ebiten environment has been torn
  down.

## Headless CPU renderer

`github.com/davemane42/EbitenDualGrid/image` (package `image`) provides an
optional standard-library `*image.RGBA` renderer consuming the same core queries.
It caches chunks by `ChunkVersion` and blits premultiplied tiles with
`image/draw`.

```go
import cpurender "github.com/davemane42/EbitenDualGrid/image"

renderer := cpurender.NewRenderer(dg)
viewport := renderer.Render(image.Rect(0, 0, 320, 200))
world := renderer.RenderWorld()
renderer.Draw(dst, worldView) // composite into an existing *image.RGBA without clearing
```

It is intended for headless previews, exports, and golden tests, not as a
replacement for the Ebiten GPU fast path.

## Core render-plan queries

Adapters and tools can consume core data directly:

```go
type Quad struct {
    Layer   TileType
    Texture *image.RGBA
    Src     image.Rectangle // selected slot in Material.Texture
    Dst     image.Rectangle // sprite rectangle in world pixels
}

func (dg *DualGrid) WorldBounds() image.Rectangle
func (dg *DualGrid) ChunkRange(worldView image.Rectangle) (min, max image.Point, ok bool)
func (dg *DualGrid) ChunkBounds(pos image.Point) image.Rectangle
func (dg *DualGrid) AppendChunkQuads(dst []Quad, pos image.Point) []Quad
func (dg *DualGrid) AppendDebugRects(dst []DebugRect, worldView image.Rectangle) []DebugRect
func (dg *DualGrid) ChunkVersion(pos image.Point) uint64
```

`Quad.Dst` is in world pixels; adapters subtract `ChunkBounds(pos).Min` for a
chunk-local render target. Quads are emitted in layer order and include
oversized artwork, origins, overhang, overlays, `AutoCap`, and variant slots.
Adapters must not reimplement tile selection, clipping, or debug geometry.

## Save and restore

`Marshal` returns `([]byte, error)`, and `Unmarshal` returns `(*DualGrid, error)`. `Marshal` wraps the version 2 gob payload (`SerializationVersion = 2`) in a zlib-compressed container starting with magic `DGRD`, a container version byte, an encoding byte, and the uncompressed payload length. `MarshalUncompressed` writes the legacy uncompressed version 2 gob payload for debugging/inspection. `Unmarshal` reads both compressed saves and legacy uncompressed version 2 gob payloads; older library versions cannot read the new compressed container. Older version 1 binary payloads are not compatible.

```go
data, err := dg.Marshal()
if err != nil {
    return err
}
loaded, err := dualgrid.Unmarshal(data)
if err != nil {
    return err
}
```

`Unmarshal` rejects incompatible versions, malformed data, invalid dimensions, and mismatched cell counts. It restores:

- Tile size and logical grid dimensions.
- Default material and cell values.
- Material layer order and names.

It does not restore textures, cell geometry, origins, or variant data. Reattach fully constructed materials by name before rendering, and create a renderer for the loaded grid:

```go
for i, layer := range loaded.Layers {
    if layer.Name == "" {
        continue
    }
    if material, ok := currentGrid.GetMaterial(layer.Name); ok {
        loaded.Layers[i] = material
    }
}
renderer := ebitenrender.NewRenderer(loaded)
```

The editor names every material in all modes. Its loader restores named layers from the current mode and rejects missing names or layer-count mismatches. For compatibility with older editor saves that have the same layer count, unnamed layers are restored by their existing layer order.

## Common mistakes

- Calling removed `DualGrid.DrawTo`/`DrawDebugTo`; use an adapter `Renderer` instead.
- Creating one `Renderer` and binding it to a different grid later; create a renderer per grid and call `Close` on the old one.
- Reading `*ebiten.Image` pixels (including passing it as `image.Image` to material constructors) outside the Ebiten game loop; use standard images for setup/headless work.
- Asserting `Material.Texture` is `*ebiten.Image`; it is canonical `*image.RGBA`.
- Passing a screen-space rectangle as `worldView`, or applying a camera transform that does not match it.
- Editing cells without calling `MarkRegionDirty` or `MarkDirty`.
- Using pixel coordinates directly with `SetCell` or indexing outside the grid.
- Supplying a sheet with the wrong width or a height that is not a cell-height multiple.
- Applying `WithOrigin` before `WithCellSize` and accidentally resetting it.
- Expecting unmarshaled layers to render before restoring their materials.
- Assuming layer order is independent of rendering order.

## References

- `example/simple`: basic setup, mask materials, variants, and adapter renderer.
- `example/editor`: painting, camera transforms, oversized artwork, and save/load.
- `example/perlin`: large maps, camera-relative viewports, and debug rendering.
- `example/internal/camera`: shared camera controls and coordinate conversion.
- `ebiten/renderer_test.go`: adapter pixel tests, cache lifecycle, and CPU parity checks.
- `image/renderer_test.go`: headless CPU rendering tests.
- `dualGrid_test.go`, `material_test.go`, `render_plan_test.go`, `sidecar_test.go`: pure-Go core tests.
- `serialization.go`: version 2 gob payload in a zlib-compressed container, with legacy raw gob decoding.
- `sidecar.go`: sidecar v1 schema, JSON/file load/save, and material construction.
- `render_plan.go`: chunk range/bounds, quad planning, and tile selection.
- `material_image.go`: canonical image conversion, slot copying, and mask multiplication.
- `debug.go`: cell and chunk debug geometry/colors.
- `variant.go`: all shape constants, `ParseShape`, and source-cell conversion helpers.

After integration, format changed Go files and run:

```bash
go test ./...
go vet ./...
```
