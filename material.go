package dualgrid

import (
	"errors"
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"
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
// Texture is a horizontal strip of Width by Height slots. The first 16 slots
// are the computed texture, followed by any variant tiles. OriginX and OriginY
// identify the sprite pixel anchored to the dual cell's bottom-center.
//
// Name is the material's layer name. A named material is registered by the
// DualGrid when it is added, so layer indices can be resolved from the
// material's own name.
type Material struct {
	Name       string
	Width      int
	Height     int
	OriginX    int
	OriginY    int
	TileCount  int
	Texture    *ebiten.Image
	VariantMap VariantMap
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
	if m.OriginY < m.Height {
		return Material{}, fmt.Errorf(
			"material origin Y %d is above sprite bottom %d; downward overhang is unsupported",
			m.OriginY,
			m.Height,
		)
	}
	return m, nil
}

func (m Material) normalized(tileSize int) Material {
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
	return m
}

func (m Material) overhang(tileSize int) int {
	m = m.normalized(tileSize)
	return max(0, m.OriginY-tileSize)
}

// NewMaterialFromTilemap takes a 4x4 tilemap and builds a Material.
// Cells default to tileSize squares; WithCellSize supports oversized slots.
func NewMaterialFromTilemap(
	tileSize int,
	tilemapImage *ebiten.Image,
	variants VariantSource,
	options ...MaterialOption,
) (Material, error) {
	m, err := newMaterial(tileSize, options)
	if err != nil {
		return Material{}, err
	}
	return newMaterialFromTilemap(m, tilemapImage, variants)
}

func validTilemapDimensions(img *ebiten.Image, width, height int) bool {
	bounds := img.Bounds()
	return bounds.Dx() == 4*width && bounds.Dy() >= 4*height && bounds.Dy()%height == 0
}

func newMaterialFromTilemap(m Material, tilemapImage *ebiten.Image, source VariantSource) (Material, error) {
	if !validTilemapDimensions(tilemapImage, m.Width, m.Height) {
		return Material{}, ErrTilemapDimension
	}

	variants := []Variant{}
	if source != nil {
		variants = source.sourceVariants()
	}
	sourceRows := tilemapImage.Bounds().Dy() / m.Height
	for _, variant := range variants {
		if int(variant.Shape) >= 16 {
			return Material{}, fmt.Errorf("invalid variant shape %d", variant.Shape)
		}
		if variant.Col < 0 || variant.Col >= 4 || variant.Row < 0 || variant.Row >= sourceRows {
			return Material{}, fmt.Errorf(
				"variant source cell (%d,%d) is outside the 4x%d sheet",
				variant.Col,
				variant.Row,
				sourceRows,
			)
		}
	}

	m.TileCount = 16 + len(variants)
	m.Texture = ebiten.NewImage(m.TileCount*m.Width, m.Height)
	m.VariantMap = VariantMap{}

	var opts ebiten.DrawImageOptions
	for i := range 16 {
		col, row := SourceCell(Shape(i))
		x := col * m.Width
		y := row * m.Height

		opts.GeoM.Reset()
		opts.GeoM.Translate(float64(i*m.Width), 0)

		source := tilemapImage.SubImage(image.Rect(x, y, x+m.Width, y+m.Height)).(*ebiten.Image)
		m.Texture.DrawImage(source, &opts)
	}
	for i, variant := range variants {
		slot := 16 + i
		if len(m.VariantMap[variant.Shape]) == 0 {
			m.VariantMap[variant.Shape] = append(m.VariantMap[variant.Shape], int(variant.Shape))
		}
		m.VariantMap[variant.Shape] = append(m.VariantMap[variant.Shape], slot)

		x := variant.Col * m.Width
		y := variant.Row * m.Height
		opts.GeoM.Reset()
		opts.GeoM.Translate(float64(slot*m.Width), 0)

		source := tilemapImage.SubImage(image.Rect(x, y, x+m.Width, y+m.Height)).(*ebiten.Image)
		m.Texture.DrawImage(source, &opts)
	}

	return m, nil
}

var multiplyMaskBlend = ebiten.Blend{
	BlendFactorSourceRGB:        ebiten.BlendFactorZero,
	BlendFactorSourceAlpha:      ebiten.BlendFactorZero,
	BlendFactorDestinationRGB:   ebiten.BlendFactorSourceColor,
	BlendFactorDestinationAlpha: ebiten.BlendFactorSourceAlpha,
	BlendOperationRGB:           ebiten.BlendOperationAdd,
	BlendOperationAlpha:         ebiten.BlendOperationAdd,
}

// NewMaterialFromMask takes a base texture and a 4x4 mask and builds a Material.
// WithCellSize supports oversized mask sheets sized 4*Width by 4*Height.
func NewMaterialFromMask(
	tileSize int,
	textureImage, maskImage *ebiten.Image,
	variants VariantSource,
	options ...MaterialOption,
) (Material, error) {
	m, err := newMaterial(tileSize, options)
	if err != nil {
		return Material{}, err
	}
	if textureImage.Bounds().Dx() != m.Width || textureImage.Bounds().Dy() != m.Height {
		return Material{}, ErrTextureDimension
	}
	if !validTilemapDimensions(maskImage, m.Width, m.Height) {
		return Material{}, ErrMaskDimension
	}

	multiplyOpts := &ebiten.DrawImageOptions{
		Blend: multiplyMaskBlend,
	}

	maskTileHeight := maskImage.Bounds().Dy() / m.Height

	tempImage := ebiten.NewImage(maskImage.Bounds().Dx(), maskImage.Bounds().Dy())
	defer tempImage.Deallocate()
	var stampOpts ebiten.DrawImageOptions
	for i := range maskTileHeight * 4 {
		x := (i % 4) * m.Width
		y := (i / 4) * m.Height

		stampOpts.GeoM.Reset()
		stampOpts.GeoM.Translate(float64(x), float64(y))
		tempImage.DrawImage(textureImage, &stampOpts)
	}
	tempImage.DrawImage(maskImage, multiplyOpts)

	return newMaterialFromTilemap(m, tempImage, variants)
}
