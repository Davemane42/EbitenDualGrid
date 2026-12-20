// Package dualgrid provides an engine-neutral dual-grid tiling core.
//
// A DualGrid stores logical cells, ordered material layers, and monotonic
// per-chunk render versions. Materials are built from standard image.Image
// artwork and store canonical premultiplied-alpha *image.RGBA strips. Core
// queries expose world bounds, visible chunk ranges, chunk bounds, tile quads,
// debug geometry, and dirty versions without depending on Ebiten or any GPU
// framework.
//
// Framework adapters own rendering resources and caches. The Ebiten adapter
// lives in github.com/davemane42/EbitenDualGrid/ebiten (package ebitenrender),
// and an optional pure-Go *image.RGBA renderer lives in
// github.com/davemane42/EbitenDualGrid/image.
//
// Sidecar v1 metadata written by the editor/CLI can be parsed, loaded, written,
// and converted into a Material with the package's Sidecar helpers.
package dualgrid
