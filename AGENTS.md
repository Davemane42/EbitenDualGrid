# EbitenDualGrid integration guide

Guidance for AI agents writing Go code that imports this library. For a short overview, see [README.md](README.md). Check the declarations in `dualGrid.go`, `material.go`, `variant.go`, and `render.go` when the API changes.

## Requirements

- Module: `github.com/davemane42/EbitenDualGrid`
- Go: 1.24.1 or later, matching `go.mod`.
- Ebiten: v2.8.7 in the current module; the repository is tested with v2.8+.
- Import the package as `dualgrid` and use `*ebiten.Image` for source artwork and render destinations.
- Use a positive logical tile size; material source cells must also have positive dimensions.

```go
import dualgrid "github.com/davemane42/EbitenDualGrid"
```

The examples construct grids and materials during setup, before `ebiten.RunGame`. Perform gameplay edits from `Update` and call `DrawTo` or `DrawDebugTo` from `Draw`. For automated tests that read rendered pixels, follow `dualGrid_test.go` and run the rendering checks through `ebiten.RunGame`.

## Core model

- `DualGrid.WorldGrid` contains logical cells. Cell coordinates are integer `(x, y)` positions, not pixels.
- `TileType` is a material layer index. `AddMaterial` returns the index; lower indices render below higher indices.
- `DefaultMaterial` fills the initial grid and supplies corner values outside the grid. It should identify an added layer before rendering.
- `Grid.Cells` is column-major: index `(x, y)` as `x*Grid.Height + y`.
- The rendered world size is `(Width+1)*TileSize` by `(Height+1)*TileSize` pixels.
- `SetCell` and `GetCell` do not check bounds. Use `InBounds` for coordinates derived from input.

## Construct a grid

The tilemap argument must be a 4×4 canonical shape sheet. Pass `nil` when no variants are needed.

```go
func newGroundGrid(tilemap *ebiten.Image) (dualgrid.DualGrid, error) {
    dg := dualgrid.NewDualGrid(100, 100, 16, 0)

    ground, err := dualgrid.NewMaterialFromTilemap(16, tilemap, nil)
    if err != nil {
        return dualgrid.DualGrid{}, err
    }
    ground.Name = "ground"
    groundType := dg.AddMaterial(ground)

    dg.SetCell(10, 10, groundType)
    dg.MarkRegionDirty(10, 10, 1, 1)
    return dg, nil
}
```

Set `Material.Name` before `AddMaterial` to enable name lookups. Adding another material with the same nonempty name replaces that layer and returns its existing index. Relevant helpers are `GetMaterialType`, `GetMaterial`, `HasMaterialName`, and `GetMaterialNames`.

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
- `OriginY` must be at least the cell height. Downward overhang is rejected.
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

## Render and use cameras

Call `DrawTo` from the game's `Draw` method. `worldView` is a world-pixel rectangle before applying `opts`; it is not a screen rectangle. `opts` transforms world coordinates into destination coordinates. A nil `opts` uses the identity transform.

```go
worldView := image.Rect(viewLeft, viewTop, viewRight, viewBottom)

var opts ebiten.DrawImageOptions
opts.GeoM.Translate(-float64(viewLeft), -float64(viewTop))
dg.DrawTo(screen, worldView, &opts)
```

`DrawTo` does not clear the destination, so clear or fill the screen as needed. For a camera with zoom or rotation, compute `worldView` from the visible screen corners and build the corresponding world-to-screen `GeoM`. See `example/perlin/camera.go` and `example/editor/main.go`.

Convert cursor positions to world coordinates before deriving logical cell coordinates. The editor uses this mapping for the dual-grid corner positions:

```go
worldX, worldY := camera.ScreenToWorld(ebiten.CursorPosition())
tileX := (int(worldX) - dg.TileSize/2) / dg.TileSize
tileY := (int(worldY) - dg.TileSize/2) / dg.TileSize
```

Draw the debug overlay after the normal render with the same arguments:

```go
dg.DrawTo(screen, worldView, &opts)
dg.DrawDebugTo(screen, worldView, &opts)
```

The overlay does not invalidate rendered content. Views containing more than 16,384 logical cells show chunk borders without individual cell borders.

## Save and restore

`Marshal` returns `([]byte, error)`. The current format is Go gob data with `SerializationVersion` 2; older version 1 binary payloads are not compatible.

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

It does not restore textures, cell geometry, origins, or variant data. Reattach fully constructed materials by name before rendering:

```go
for i, layer := range loaded.Layers {
    if layer.Name == "" {
        continue
    }
    if material, ok := currentGrid.GetMaterial(layer.Name); ok {
        loaded.Layers[i] = material
    }
}
```

## Common mistakes

- Passing a screen-space rectangle as `worldView`, or applying a camera transform that does not match it.
- Editing cells without calling `MarkRegionDirty` or `MarkDirty`.
- Using pixel coordinates directly with `SetCell` or indexing outside the grid.
- Supplying a sheet with the wrong width or a height that is not a cell-height multiple.
- Applying `WithOrigin` before `WithCellSize` and accidentally resetting it.
- Expecting unmarshaled layers to render before restoring their materials.
- Assuming layer order is independent of rendering order.

## References

- `example/simple`: basic setup, mask materials, and variants.
- `example/editor`: painting, camera transforms, oversized artwork, and save/load.
- `example/perlin`: large maps, camera-relative viewports, and debug rendering.
- `dualGrid_test.go`: serialization and rendering-pixel checks.
- `variant.go`: all shape constants and source-cell conversion helpers.

After integration, format changed Go files and run:

```bash
go test ./...
go vet ./...
```
