package dualgrid

import (
	"fmt"
	"image"
	"image/draw"
)

// ToPremultipliedRGBA converts source to an origin-normalized, premultiplied
// RGBA image. A nil source returns nil.
func ToPremultipliedRGBA(source image.Image) *image.RGBA {
	if source == nil {
		return nil
	}
	bounds := source.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(out, out.Bounds(), source, bounds.Min, draw.Src)
	return out
}

// ToUnpremultipliedNRGBA converts a premultiplied RGBA image to a straight
// alpha NRGBA image with the same bounds. A nil source returns nil.
func ToUnpremultipliedNRGBA(source *image.RGBA) *image.NRGBA {
	if source == nil {
		return nil
	}
	out := image.NewNRGBA(source.Bounds())
	draw.Draw(out, out.Bounds(), source, source.Bounds().Min, draw.Src)
	return out
}

// MultiplyMaskChannel multiplies one premultiplied color channel by an 8-bit
// premultiplied mask channel using deterministic integer truncation.
func MultiplyMaskChannel(channel, mask uint8) uint8 {
	return uint8(uint16(channel) * uint16(mask) / 255)
}

func validTilemapDimensions(img image.Image, width, height int) bool {
	if img == nil || width <= 0 || height <= 0 {
		return false
	}
	bounds := img.Bounds()
	return bounds.Dx() == 4*width && bounds.Dy() >= 4*height && bounds.Dy()%height == 0
}

func copyPremultipliedCell(
	dst *image.RGBA,
	dstX, dstY int,
	src *image.RGBA,
	srcX, srcY, width, height int,
) {
	rowBytes := width * 4
	for y := range height {
		dstOffset := dst.PixOffset(dstX, dstY+y)
		srcOffset := src.PixOffset(srcX, srcY+y)
		copy(
			dst.Pix[dstOffset:dstOffset+rowBytes],
			src.Pix[srcOffset:srcOffset+rowBytes],
		)
	}
}

func newMaterialFromTilemap(m Material, tilemapImage image.Image, source VariantSource) (Material, error) {
	if !validTilemapDimensions(tilemapImage, m.Width, m.Height) {
		return Material{}, ErrTilemapDimension
	}
	return buildMaterialFromRGBA(m, ToPremultipliedRGBA(tilemapImage), source)
}

func buildMaterialFromRGBA(m Material, sheet *image.RGBA, source VariantSource) (Material, error) {
	if sheet == nil || !validTilemapDimensions(sheet, m.Width, m.Height) {
		return Material{}, ErrTilemapDimension
	}

	variants := []Variant{}
	if source != nil {
		variants = source.sourceVariants()
	}
	sourceRows := sheet.Bounds().Dy() / m.Height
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
	m.Texture = image.NewRGBA(image.Rect(0, 0, m.TileCount*m.Width, m.Height))
	m.VariantMap = VariantMap{}

	copySlot := func(slot, col, row int) {
		copyPremultipliedCell(
			m.Texture,
			slot*m.Width,
			0,
			sheet,
			col*m.Width,
			row*m.Height,
			m.Width,
			m.Height,
		)
	}
	for i := range 16 {
		col, row := SourceCell(Shape(i))
		copySlot(i, col, row)
	}
	for i, variant := range variants {
		slot := 16 + i
		if len(m.VariantMap[variant.Shape]) == 0 {
			m.VariantMap[variant.Shape] = append(m.VariantMap[variant.Shape], int(variant.Shape))
		}
		m.VariantMap[variant.Shape] = append(m.VariantMap[variant.Shape], slot)
		copySlot(slot, variant.Col, variant.Row)
	}

	return m, nil
}

func newMaterialFromMask(
	m Material,
	textureImage, maskImage image.Image,
	source VariantSource,
) (Material, error) {
	if textureImage == nil ||
		textureImage.Bounds().Dx() != m.Width ||
		textureImage.Bounds().Dy() != m.Height {
		return Material{}, ErrTextureDimension
	}
	if !validTilemapDimensions(maskImage, m.Width, m.Height) {
		return Material{}, ErrMaskDimension
	}

	texture := ToPremultipliedRGBA(textureImage)
	mask := ToPremultipliedRGBA(maskImage)
	maskTileHeight := mask.Bounds().Dy() / m.Height
	masked := image.NewRGBA(image.Rect(0, 0, mask.Bounds().Dx(), mask.Bounds().Dy()))

	for i := range maskTileHeight * 4 {
		col := i % 4
		row := i / 4
		cellX := col * m.Width
		cellY := row * m.Height
		for y := range m.Height {
			maskOffset := mask.PixOffset(cellX, cellY+y)
			textureOffset := texture.PixOffset(0, y)
			dstOffset := masked.PixOffset(cellX, cellY+y)
			for x := range m.Width {
				maskIndex := maskOffset + x*4
				textureIndex := textureOffset + x*4
				dstIndex := dstOffset + x*4
				masked.Pix[dstIndex] = MultiplyMaskChannel(texture.Pix[textureIndex], mask.Pix[maskIndex])
				masked.Pix[dstIndex+1] = MultiplyMaskChannel(texture.Pix[textureIndex+1], mask.Pix[maskIndex+1])
				masked.Pix[dstIndex+2] = MultiplyMaskChannel(texture.Pix[textureIndex+2], mask.Pix[maskIndex+2])
				masked.Pix[dstIndex+3] = MultiplyMaskChannel(texture.Pix[textureIndex+3], mask.Pix[maskIndex+3])
			}
		}
	}

	return buildMaterialFromRGBA(m, masked, source)
}
