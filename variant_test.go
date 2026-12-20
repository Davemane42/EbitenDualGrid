package dualgrid

import "testing"

func TestSourceCellLayout(t *testing.T) {
	sourceShapes := [16]Shape{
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
	for index, wantShape := range sourceShapes {
		col, row := index%4, index/4
		t.Run(wantShape.String(), func(t *testing.T) {
			gotShape, ok := ShapeFromSourceCell(col, row)
			if !ok || gotShape != wantShape {
				t.Fatalf("ShapeFromSourceCell(%d, %d) = %v, %t; want %v, true", col, row, gotShape, ok, wantShape)
			}
			gotCol, gotRow := SourceCell(wantShape)
			if gotCol != col || gotRow != row {
				t.Fatalf("SourceCell(%v) = (%d, %d), want (%d, %d)", wantShape, gotCol, gotRow, col, row)
			}
		})
	}
}

func TestSourceCellLayoutRejectsInvalidInput(t *testing.T) {
	if shape, ok := ShapeFromSourceCell(4, 0); ok {
		t.Fatalf("ShapeFromSourceCell(4, 0) = %v, true; want false", shape)
	}
	if col, row := SourceCell(Shape(16)); col != -1 || row != -1 {
		t.Fatalf("SourceCell(Shape(16)) = (%d, %d), want (-1, -1)", col, row)
	}
}
