# TODO

## Variant / mask editor

- [ ] Move `EbitenGame/tools/autotile_editor` into this repo (e.g.
  `tools/autotile_editor`, same Go module) and import the local package
  directly instead of the `replace github.com/davemane42/EbitenDualGrid`
  dependency. Delete the duplicated `tileOrder`/`inverseTileOrder` tables in
  favor of exported library helpers.
- [ ] Extend the editor from fixed 4×4 presets to a 4×N mask/sheet editor:
  - Load a mask or pre-authored sheet, show a labeled grid with cell index,
    column/row, bitmask, and shape name.
  - Keep the existing workflow (assign atlas tile → slot, generate from mask,
    preview, export) and add a variant row workflow: select an extra cell,
    assign it to a named shape, or auto-suggest the shape with a confidence
    warning for organic masks.
  - Support per-material cell size (`W×H`, e.g. 16×32 tall walls), origin
    offset, and a preview that shows tall/wall art.
  - One-key save/export: write the material strip PNG plus a sidecar JSON
    beside it.
- [ ] Define the sidecar format next to the PNG, e.g.
  `assets/data/grassMask.autotile.json`:
  ```json
  {
    "version": 1,
    "image": "grassMask.png",
    "tileSize": 16,
    "cellWidth": 16,
    "cellHeight": 16,
    "originX": 0,
    "originY": 0,
    "variants": [
      {"shape": "right_edge", "col": 0, "row": 4},
      {"shape": "bottom_edge", "col": 1, "row": 4}
    ]
  }
  ```
  For pure spritesheet materials, store the 16 source cells and any extra
  variant cells as atlas tile indices instead of mask cells.
- [ ] Add library-side loading:
  - `LoadVariantSpec(path)` / `LoadVariantSpecBeside(pngPath)`.
  - `NewMaterialFromMaskFile(texturePath, maskPath)` should auto-load the
    sidecar when present, so runtime code needs no manual `VariantMap`.
  - Export shape names and `String()` from the library so the editor and the
    sidecar use the same vocabulary.

## Autotile importer / converter

- [ ] Add an import mode to the editor that loads a texture atlas and converts
  other autotile schemes into the dual-grid format.
  - 16-tile Wang sets (2-edge and 2-corner), including Tiled's Wang sheet order.
  - 47-tile blob sets, with data-driven presets for common orders (Tiled,
    Godot, RPG Maker, community sheets) plus a custom order.
  - RPG Maker A2/A3-style 2×3 quadrant autotiles: slice the quadrant blocks
    and compose the 47/48 variants.
  - Godot terrain tilesets: support the 16-corner and 47-side/corner layouts;
    optionally read terrain peering bits from a text `.tres` and otherwise
    rely on a layout preset plus manual mapping.
  - Custom mapping mode: show the source grid and let each cell be assigned a
    named dual-grid shape, with optional flips/rotations.
- [ ] Conversion output is intentionally just one 4×4 dual-grid PNG.
  - Fill the 16 canonical slots in the source order expected by
    `NewMaterialFromTilemap`; no variants, metadata, or sidecar files are
    produced by the importer.
  - If a slot cannot be resolved from the source sheet, fill that cell with
    solid red (or another configurable placeholder color) so gaps are obvious
    both in the editor preview and in the exported PNG.
  - When a scheme supplies multiple candidate tiles for one slot, pick one
    representative (first, or best confidence) and report the ignored
    candidates in the status/log.
  - Warn about or skip source tiles that cannot be represented by the
    4-quadrant model, and show which of the 16 output slots ended up as
    placeholders.
  - Preview the converted 4×4 result through the existing dual-grid renderer
    before exporting.
- [ ] Keep importer presets data-driven (JSON layout tables) so new Wang/blob/
  RPG Maker/Godot orders can be added without code changes.
