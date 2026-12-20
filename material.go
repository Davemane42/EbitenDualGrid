package dualgrid

import (
	"errors"
	"fmt"
	"image"
)

var (
	// ErrTilemapDimension reports an invalid tilemap sheet size.
	ErrTilemapDimension = errors.New("tilemap image has invalid dimensions")
	// ErrTextureDimension reports an invalid base texture size.
	ErrTextureDimension = errors.New("texture image has invalid dimensions")
	// ErrMaskDimension reports an invalid mask sheet size.
	ErrMaskDimension = errors.New("mask image has invalid dimensions")
)

// Material holds the pre-processed texture strip and variant data for one tile type.
//
// Texture is a horizontal strip of Width by Height slots in canonical
// premultiplied-alpha RGBA format. The first 16 slots are the computed
// canonical shapes followed by any variant tiles. Slot n starts at
// x = n*Width. OriginX and OriginY identify the sprite pixel anchored to the
// dual cell's bottom-center.
// CellOverlay draws the Full slot over each logical cell instead of drawing the
// canonical dual-grid shapes, covering lower-layer artwork within those cells.
// The default material also covers the outer world margins. Overlays use the
// same origin, overhang geometry, and Full-shape variants as canonical tiles.
// AutoCap extends north-facing caps into higher layers above and removes
// redundant south-facing segments between two neighboring caps.
//
// Name is the material's layer name. A named material is registered by the
// DualGrid when it is added, so layer indices can be resolved from the
// material's own name.
type Material struct {
	Name        string
	CellOverlay bool
	AutoCap     bool
	Width       int
	Height      int
	OriginX     int
	OriginY     int
	TileCount   int
	Texture     *image.RGBA
	VariantMap  VariantMap
}

// MaterialOption configures material cell geometry.
type MaterialOption func(*Material) error

// WithCellSize sets source slot dimensions and resets the origin to bottom-center.
func WithCellSize(width, height int) MaterialOption {
	return func(m *Material) error {
		if width <= 0 || height <= 0 {
			return fmt.Errorf("material cell size must be positive, got %dx%d", width, height)
		}
		m.Width = width
		m.Height = height
		m.OriginX = width / 2
		m.OriginY = height
		return nil
	}
}

// WithOrigin sets the sprite pixel anchored to the dual cell's bottom-center.
func WithOrigin(x, y int) MaterialOption {
	return func(m *Material) error {
		m.OriginX = x
		m.OriginY = y
		return nil
	}
}

func newMaterial(tileSize int, options []MaterialOption) (Material, error) {
	m := Material{
		Width:   tileSize,
		Height:  tileSize,
		OriginX: tileSize / 2,
		OriginY: tileSize,
	}
	for _, option := range options {
		if err := option(&m); err != nil {
			return Material{}, err
		}
	}
	left := tileSize/2 - m.OriginX
	if left < 0 || left+m.Width > tileSize {
		return Material{}, fmt.Errorf(
			"material origin (%d,%d) and width %d exceed logical tile width %d",
			m.OriginX,
			m.OriginY,
			m.Width,
			tileSize,
		)
	}
	if m.OriginY < 0 {
		return Material{}, fmt.Errorf("material origin Y %d must be non-negative", m.OriginY)
	}
	return m, nil
}

// normalize fills default cell geometry for materials assembled by hand or restored from storage.
func (m *Material) normalize(tileSize int) {
	if m.Width <= 0 {
		m.Width = tileSize
	}
	if m.Height <= 0 {
		m.Height = tileSize
	}
	if m.OriginX == 0 && m.OriginY == 0 {
		m.OriginX = m.Width / 2
		m.OriginY = m.Height
	}
}

func (m *Material) overhangs(tileSize int) (top, bottom int) {
	height := m.Height
	if height <= 0 {
		height = tileSize
	}
	originY := m.OriginY
	if m.OriginX == 0 && originY == 0 {
		originY = height
	}
	return max(0, originY-tileSize), max(0, height-originY)
}

// NewMaterialFromTilemap takes a 4xN tilemap sheet and builds a Material.
// Cells default to tileSize squares; WithCellSize supports oversized slots.
// The sheet is converted to premultiplied RGBA before its slots are copied.
func NewMaterialFromTilemap(
	tileSize int,
	tilemapImage image.Image,
	variants VariantSource,
	options ...MaterialOption,
) (Material, error) {
	m, err := newMaterial(tileSize, options)
	if err != nil {
		return Material{}, err
	}
	return newMaterialFromTilemap(m, tilemapImage, variants)
}

// NewMaterialFromMask takes a base texture and a 4xN mask and builds a Material.
// WithCellSize supports oversized mask sheets sized 4*Width by 4*Height.
// The premultiplied texture is repeated across the mask and multiplied by the
// premultiplied mask channels.
func NewMaterialFromMask(
	tileSize int,
	textureImage, maskImage image.Image,
	variants VariantSource,
	options ...MaterialOption,
) (Material, error) {
	m, err := newMaterial(tileSize, options)
	if err != nil {
		return Material{}, err
	}
	return newMaterialFromMask(m, textureImage, maskImage, variants)
}
