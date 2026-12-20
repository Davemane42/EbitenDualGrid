package dualgrid

import (
	"fmt"
	"sort"
)

// Shape identifies one of the 16 canonical dual-grid bitmasks.
type Shape uint8

const (
	MaskNone         Shape = 0
	MaskOuterBR      Shape = 1
	MaskOuterBL      Shape = 2
	MaskBottomEdge   Shape = 3
	MaskOuterTR      Shape = 4
	MaskRightEdge    Shape = 5
	MaskDiagonalBLTR Shape = 6
	MaskInnerBR      Shape = 7
	MaskOuterTL      Shape = 8
	MaskDiagonalTLBR Shape = 9
	MaskLeftEdge     Shape = 10
	MaskInnerBL      Shape = 11
	MaskTopEdge      Shape = 12
	MaskInnerTR      Shape = 13
	MaskInnerTL      Shape = 14
	MaskFull         Shape = 15
)

const (
	None         = MaskNone
	OuterBR      = MaskOuterBR
	OuterBL      = MaskOuterBL
	BottomEdge   = MaskBottomEdge
	OuterTR      = MaskOuterTR
	RightEdge    = MaskRightEdge
	DiagonalBLTR = MaskDiagonalBLTR
	InnerBR      = MaskInnerBR
	OuterTL      = MaskOuterTL
	DiagonalTLBR = MaskDiagonalTLBR
	LeftEdge     = MaskLeftEdge
	InnerBL      = MaskInnerBL
	TopEdge      = MaskTopEdge
	InnerTR      = MaskInnerTR
	InnerTL      = MaskInnerTL
	Full         = MaskFull
)

var shapeNames = [16]string{
	"none",
	"outer_br",
	"outer_bl",
	"bottom_edge",
	"outer_tr",
	"right_edge",
	"diagonal_bl_tr",
	"inner_br",
	"outer_tl",
	"diagonal_tl_br",
	"left_edge",
	"inner_bl",
	"top_edge",
	"inner_tr",
	"inner_tl",
	"full",
}

// String returns the shape's stable lowercase name.
func (s Shape) String() string {
	if int(s) >= len(shapeNames) {
		return fmt.Sprintf("Shape(%d)", s)
	}
	return shapeNames[s]
}

// Variant assigns a source cell to a canonical shape.
type Variant struct {
	Shape Shape
	Col   int
	Row   int
}

// Variants assigns source cells explicitly. Output slots follow declaration order.
type Variants []Variant

// VariantRows assigns each row's cells to shapes from left to right.
// Rows are processed in ascending numeric order.
type VariantRows map[int][]Shape

// VariantMap maps a canonical shape to flat source cell indices.
// Prefer VariantRows or Variants for new code.
type VariantMap [16][]int

// VariantSource is a variant layout accepted by material constructors.
type VariantSource interface {
	sourceVariants() []Variant
}

func (v Variants) sourceVariants() []Variant {
	return v
}

func (v VariantRows) sourceVariants() []Variant {
	rows := make([]int, 0, len(v))
	for row := range v {
		rows = append(rows, row)
	}
	sort.Ints(rows)

	variants := []Variant{}
	for _, row := range rows {
		for col, shape := range v[row] {
			variants = append(variants, Variant{Shape: shape, Col: col, Row: row})
		}
	}
	return variants
}

func (v VariantMap) sourceVariants() []Variant {
	variants := []Variant{}
	for shape, indices := range v {
		for _, index := range indices {
			variants = append(variants, Variant{
				Shape: Shape(shape),
				Col:   index % 4,
				Row:   index / 4,
			})
		}
	}
	return variants
}

// canonicalSourceOrder maps positions in the 4x4 source sheet to their shapes.
var canonicalSourceOrder = [16]Shape{
	MaskOuterBL,
	MaskRightEdge,
	MaskInnerBL,
	MaskBottomEdge,
	MaskDiagonalTLBR,
	MaskInnerBR,
	MaskFull,
	MaskInnerTL,
	MaskOuterTR,
	MaskTopEdge,
	MaskInnerTR,
	MaskLeftEdge,
	MaskNone,
	MaskOuterBR,
	MaskDiagonalBLTR,
	MaskOuterTL,
}

// ParseShape resolves a stable lowercase shape name such as "right_edge".
func ParseShape(name string) (Shape, bool) {
	for index := range 16 {
		shape := Shape(index)
		if shape.String() == name {
			return shape, true
		}
	}
	return 0, false
}

// SourceCell returns the canonical source cell for shape.
// Invalid shapes return (-1, -1).
func SourceCell(shape Shape) (col, row int) {
	for index, sourceShape := range canonicalSourceOrder {
		if sourceShape == shape {
			return index % 4, index / 4
		}
	}
	return -1, -1
}

// ShapeFromSourceCell resolves a canonical 4x4 source cell to its shape.
func ShapeFromSourceCell(col, row int) (Shape, bool) {
	if col < 0 || col >= 4 || row < 0 || row >= 4 {
		return 0, false
	}
	return canonicalSourceOrder[row*4+col], true
}
