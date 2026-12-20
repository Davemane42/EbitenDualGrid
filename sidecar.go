package dualgrid

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SidecarVersion is the sidecar metadata schema version written by builders
// and required by validation/loading.
const SidecarVersion = 1

// SidecarVariant assigns a source cell to a canonical shape. Name is optional
// metadata (for example, an editor label) and does not affect runtime variant
// selection.
type SidecarVariant struct {
	Name  string `json:"name,omitempty"`
	Shape string `json:"shape"`
	Col   int    `json:"col"`
	Row   int    `json:"row"`
}

// Sidecar describes a generated 4xN dual-grid source sheet and its material
// geometry. It is written beside exported PNG sheets by the editor/CLI and can
// be used to build a runtime Material with NewMaterialFromSidecar.
type Sidecar struct {
	Version    int              `json:"version"`
	Image      string           `json:"image"`
	TileSize   int              `json:"tileSize"`
	CellWidth  int              `json:"cellWidth"`
	CellHeight int              `json:"cellHeight"`
	OriginX    int              `json:"originX"`
	OriginY    int              `json:"originY"`
	Variants   []SidecarVariant `json:"variants"`
}

// BuildSidecarFromVariants constructs version 1 sidecar metadata from explicit
// shape assignments. Names are trimmed, entries shaped "none" are omitted, and
// variants are normalized to row-major order.
func BuildSidecarFromVariants(
	imagePath string,
	tileSize, cellWidth, cellHeight, originX, originY int,
	variants []SidecarVariant,
) (Sidecar, error) {
	if cellHeight <= 0 {
		return Sidecar{}, fmt.Errorf("source cell height must be positive")
	}
	normalized := make([]SidecarVariant, 0, len(variants))
	seen := make(map[[2]int]bool, len(variants))
	for _, variant := range variants {
		shape, err := validateSidecarVariant(variant)
		if err != nil {
			return Sidecar{}, err
		}
		if shape == MaskNone {
			continue
		}
		key := [2]int{variant.Col, variant.Row}
		if seen[key] {
			return Sidecar{}, fmt.Errorf(
				"duplicate sidecar variant at col %d, row %d",
				variant.Col,
				variant.Row,
			)
		}
		seen[key] = true
		normalized = append(normalized, SidecarVariant{
			Name:  strings.TrimSpace(variant.Name),
			Shape: shape.String(),
			Col:   variant.Col,
			Row:   variant.Row,
		})
	}
	sort.SliceStable(normalized, func(left, right int) bool {
		if normalized[left].Row != normalized[right].Row {
			return normalized[left].Row < normalized[right].Row
		}
		return normalized[left].Col < normalized[right].Col
	})
	return Sidecar{
		Version:    SidecarVersion,
		Image:      filepath.Base(imagePath),
		TileSize:   tileSize,
		CellWidth:  cellWidth,
		CellHeight: cellHeight,
		OriginX:    originX,
		OriginY:    originY,
		Variants:   normalized,
	}, nil
}

// BuildSidecarFromSheet derives variant assignments from an output 4xN sheet
// and constructs version 1 sidecar metadata for an export.
func BuildSidecarFromSheet(
	imagePath string,
	tileSize, cellWidth, cellHeight, originX, originY int,
	sheet image.Image,
) (Sidecar, error) {
	if sheet == nil {
		return Sidecar{}, fmt.Errorf("output image is nil")
	}
	if cellHeight <= 0 {
		return Sidecar{}, fmt.Errorf("source cell height must be positive")
	}
	rows := sheet.Bounds().Dy() / cellHeight
	variants := []SidecarVariant{}
	for row := 4; row < rows; row++ {
		for col := range 4 {
			shape, ok := ShapeFromSourceCell(col, row%4)
			if !ok || shape == MaskNone {
				continue
			}
			variants = append(variants, SidecarVariant{
				Shape: shape.String(),
				Col:   col,
				Row:   row,
			})
		}
	}
	return BuildSidecarFromVariants(
		imagePath,
		tileSize,
		cellWidth,
		cellHeight,
		originX,
		originY,
		variants,
	)
}

func validateSidecarVariant(variant SidecarVariant) (Shape, error) {
	shape, ok := ParseShape(variant.Shape)
	if !ok {
		return 0, fmt.Errorf("invalid sidecar shape %q", variant.Shape)
	}
	if variant.Col < 0 || variant.Col >= 4 {
		return 0, fmt.Errorf("sidecar variant column %d is outside 0..3", variant.Col)
	}
	if variant.Row < 4 {
		return 0, fmt.Errorf("sidecar variant row %d must be at least 4", variant.Row)
	}
	return shape, nil
}

// Validate checks the sidecar version, material geometry, and variant entries.
func (s Sidecar) Validate() error {
	if s.Version != SidecarVersion {
		return fmt.Errorf("unsupported sidecar version %d (want %d)", s.Version, SidecarVersion)
	}
	if s.TileSize <= 0 {
		return fmt.Errorf("sidecar tile size must be positive")
	}
	if _, err := newMaterial(s.TileSize, []MaterialOption{
		WithCellSize(s.CellWidth, s.CellHeight),
		WithOrigin(s.OriginX, s.OriginY),
	}); err != nil {
		return fmt.Errorf("invalid sidecar geometry: %w", err)
	}
	seen := make(map[[2]int]bool, len(s.Variants))
	for _, variant := range s.Variants {
		shape, err := validateSidecarVariant(variant)
		if err != nil {
			return err
		}
		if shape == MaskNone {
			continue
		}
		key := [2]int{variant.Col, variant.Row}
		if seen[key] {
			return fmt.Errorf(
				"duplicate sidecar variant at col %d, row %d",
				variant.Col,
				variant.Row,
			)
		}
		seen[key] = true
	}
	return nil
}

// NewMaterial builds a runtime Material from a sidecar and its 4xN sheet.
func (s Sidecar) NewMaterial(sheet image.Image) (Material, error) {
	if err := s.Validate(); err != nil {
		return Material{}, err
	}
	variants := make(Variants, 0, len(s.Variants))
	for _, variant := range s.Variants {
		shape, err := validateSidecarVariant(variant)
		if err != nil {
			return Material{}, err
		}
		if shape == MaskNone {
			continue
		}
		variants = append(variants, Variant{
			Shape: shape,
			Col:   variant.Col,
			Row:   variant.Row,
		})
	}
	return NewMaterialFromTilemap(
		s.TileSize,
		sheet,
		variants,
		WithCellSize(s.CellWidth, s.CellHeight),
		WithOrigin(s.OriginX, s.OriginY),
	)
}

// NewMaterialFromSidecar builds a runtime Material from sidecar metadata and
// its 4xN source sheet.
func NewMaterialFromSidecar(sidecar Sidecar, sheet image.Image) (Material, error) {
	return sidecar.NewMaterial(sheet)
}

// EncodeSidecar encodes sidecar metadata as indented JSON without a trailing
// newline.
func EncodeSidecar(sidecar Sidecar) ([]byte, error) {
	data, err := json.MarshalIndent(sidecar, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode sidecar: %w", err)
	}
	return data, nil
}

// ParseSidecar decodes sidecar metadata JSON.
func ParseSidecar(data []byte) (Sidecar, error) {
	var sidecar Sidecar
	if err := json.Unmarshal(data, &sidecar); err != nil {
		return Sidecar{}, fmt.Errorf("decode sidecar: %w", err)
	}
	return sidecar, nil
}

// LoadSidecar reads and validates sidecar metadata from path.
func LoadSidecar(path string) (Sidecar, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Sidecar{}, fmt.Errorf("read sidecar: %w", err)
	}
	sidecar, err := ParseSidecar(data)
	if err != nil {
		return Sidecar{}, err
	}
	if err := sidecar.Validate(); err != nil {
		return Sidecar{}, err
	}
	return sidecar, nil
}

// LoadMaterialFromSidecar loads a validated sidecar and decodes its PNG sheet
// into a runtime Material. If sheetPath is empty, the sheet is resolved from
// the sidecar's directory using Sidecar.Image.
func LoadMaterialFromSidecar(sidecarPath, sheetPath string) (Material, error) {
	sidecar, err := LoadSidecar(sidecarPath)
	if err != nil {
		return Material{}, err
	}
	if sheetPath == "" {
		if sidecar.Image == "" {
			return Material{}, fmt.Errorf("sidecar image path is empty")
		}
		sheetPath = filepath.Join(filepath.Dir(sidecarPath), filepath.FromSlash(sidecar.Image))
	}
	file, err := os.Open(sheetPath)
	if err != nil {
		return Material{}, fmt.Errorf("open sidecar sheet: %w", err)
	}
	defer file.Close()
	sheet, err := png.Decode(file)
	if err != nil {
		return Material{}, fmt.Errorf("decode sidecar sheet: %w", err)
	}
	return sidecar.NewMaterial(sheet)
}

// WriteSidecar writes sidecar metadata as indented JSON.
func WriteSidecar(path string, sidecar Sidecar) error {
	data, err := EncodeSidecar(sidecar)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write sidecar: %w", err)
	}
	return nil
}
