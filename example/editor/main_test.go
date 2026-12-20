package main

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"testing"

	dualgrid "github.com/davemane42/EbitenDualGrid"
	ebitenrender "github.com/davemane42/EbitenDualGrid/ebiten"
	"github.com/davemane42/EbitenDualGrid/example/internal/camera"
	"github.com/hajimehoshi/ebiten/v2"
)

type editorRenderGame struct {
	game  *Game
	frame int
	err   error
}

func (g *editorRenderGame) Update() error {
	switch g.frame {
	case 1:
		g.game.switchMode(ForestMode{})
		g.err = errors.Join(g.err, checkForestPreset(g.game.DualGrid))
		tallGrass, ok := g.game.DualGrid.GetMaterialType(forestTallGrassMaterialName)
		if !ok {
			g.err = errors.Join(g.err, errors.New("forest tall grass material is missing"))
		} else {
			selectedMaterial = int(tallGrass)
		}
	case 2:
		g.game.switchMode(CaveMode{})
		wallType, ok := g.game.DualGrid.GetMaterialType(caveRockWallMaterialName)
		if !ok {
			g.err = errors.Join(g.err, errors.New("cave rock wall material is missing"))
		} else {
			selectedMaterial = int(wallType)
		}
	case 3:
		g.err = errors.Join(
			g.err,
			checkCavePreset(g.game.DualGrid),
			checkEditorMaterialRestoration(g.game.DualGrid),
		)
		g.game.switchMode(DungeonMode{})
	case 4:
		g.err = errors.Join(
			g.err,
			checkDungeonPreset(g.game.DualGrid),
			checkDungeonFloorPixels(g.game.DualGrid),
			checkEditorMaterialRestoration(g.game.DualGrid),
		)
		return ebiten.Termination
	}
	g.frame++
	return nil
}

func (g *editorRenderGame) Draw(screen *ebiten.Image) {
	g.game.Draw(screen)
	g.err = errors.Join(g.err, checkEditorHotbar(screen, g.game.DualGrid))
}

func (g *editorRenderGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return g.game.Layout(outsideWidth, outsideHeight)
}

func TestEditorRenderingAndModeSwitch(t *testing.T) {
	showCorners = true
	showGrid = true
	showWorldGrid = true
	showTextures = true

	game := &Game{Camera: camera.New(2, 480, 320)}
	game.switchMode(DungeonMode{})
	testGame := &editorRenderGame{game: game}
	if err := ebiten.RunGame(testGame); err != nil {
		t.Fatal(err)
	}
	if testGame.err != nil {
		t.Fatal(testGame.err)
	}
}

func TestModeNames(t *testing.T) {
	tests := []struct {
		mode Mode
		want string
	}{
		{mode: DungeonMode{}, want: "Dungeon"},
		{mode: ForestMode{}, want: "Forest"},
		{mode: CaveMode{}, want: "Cave"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := tt.mode.GetName(); got != tt.want {
				t.Fatalf("mode name = %q, want %q", got, tt.want)
			}
		})
	}
}

func checkEditorHotbar(screen *ebiten.Image, dg *dualgrid.DualGrid) error {
	material := dg.Layers[selectedMaterial]
	shape := hotbarPreviewShape(selectedMaterial)
	sourceX := int(shape) * material.Width
	preview := material.Texture.SubImage(image.Rect(
		sourceX,
		0,
		sourceX+material.Width,
		material.Height,
	))

	var sourcePoint image.Point
	var wantR, wantG, wantB, wantA uint32
	foundOpaque := false
	for y := range material.Height {
		for x := range material.Width {
			r, g, b, a := preview.At(sourceX+x, y).RGBA()
			if a == 0xffff {
				sourcePoint = image.Pt(x, y)
				wantR, wantG, wantB, wantA = r, g, b, a
				foundOpaque = true
				break
			}
		}
		if foundOpaque {
			break
		}
	}
	if !foundOpaque {
		return fmt.Errorf("%s preview has no opaque pixels", material.Name)
	}

	scale := min(
		float64(hotbarPreviewSize)/float64(material.Width),
		float64(hotbarPreviewSize)/float64(material.Height),
	)
	left := (screen.Bounds().Dx() - len(dg.Layers)*hotbarSlotWidth) / 2
	top := screen.Bounds().Dy() - hotbarSlotHeight - hotbarBottomGap
	slotX := left + selectedMaterial*hotbarSlotWidth
	previewWidth := float64(material.Width) * scale
	previewHeight := float64(material.Height) * scale
	x := int(float64(slotX) + (hotbarSlotWidth-previewWidth)/2 +
		(float64(sourcePoint.X)+0.5)*scale)
	y := int(float64(top+14) + (hotbarPreviewSize-previewHeight)/2 +
		(float64(sourcePoint.Y)+0.5)*scale)
	r, g, b, a := screen.At(x, y).RGBA()
	if r != wantR || g != wantG || b != wantB || a != wantA {
		return fmt.Errorf(
			"hotbar preview pixel = (%04x,%04x,%04x,%04x), want (%04x,%04x,%04x,%04x)",
			r, g, b, a,
			wantR, wantG, wantB, wantA,
		)
	}
	return nil
}

func checkDungeonFloorPixels(dg *dualgrid.DualGrid) error {
	worldSize := 17 * tileSize
	dst := ebiten.NewImage(worldSize, worldSize)
	renderer := ebitenrender.NewRenderer(dg)
	defer renderer.Close()
	renderer.Draw(dst, image.Rect(0, 0, worldSize, worldSize), nil)
	for _, point := range []image.Point{
		image.Pt(104, 40),
		image.Pt(80, 74),
		image.Pt(72, 72),
	} {
		r, g, b, a := dst.At(point.X, point.Y).RGBA()
		if a != 0xffff {
			return fmt.Errorf("floor pixel %v alpha = %04x, want opaque", point, a)
		}
		if uint8(r>>8) == voidColor.R && uint8(g>>8) == voidColor.G && uint8(b>>8) == voidColor.B {
			return fmt.Errorf("floor pixel %v retained the void backing color", point)
		}
	}
	return nil
}

func checkForestPreset(dg *dualgrid.DualGrid) error {
	names := []string{
		forestRockMaterialName,
		forestDirtMaterialName,
		forestDarkGrassMaterialName,
		forestGrassMaterialName,
		forestGreenGrassMaterialName,
		forestFlatGrassMaterialName,
		forestTallGrassMaterialName,
	}
	if len(dg.Layers) != len(names) {
		return fmt.Errorf("forest layer count = %d, want %d", len(dg.Layers), len(names))
	}
	for i, name := range names {
		if dg.Layers[i].Name != name {
			return fmt.Errorf("forest layer %d name = %q, want %q", i, dg.Layers[i].Name, name)
		}
		if got := hotbarPreviewShape(i); got != dualgrid.Full {
			return fmt.Errorf("forest hotbar slot %d preview = %s, want %s", i, got, dualgrid.Full)
		}
	}
	grassType, ok := dg.GetMaterialType(forestGrassMaterialName)
	if !ok {
		return errors.New("forest grass material is missing")
	}
	if dg.DefaultMaterial != grassType {
		return fmt.Errorf("forest default material = %d, want grass %d", dg.DefaultMaterial, grassType)
	}
	if tallGrass := dg.Layers[6]; tallGrass.Height != 2*tileSize {
		return fmt.Errorf("forest tall grass height = %d, want %d", tallGrass.Height, 2*tileSize)
	}
	for _, point := range []image.Point{image.Pt(0, 0), image.Pt(7, 3), image.Pt(15, 15)} {
		if got := dg.GetCell(point.X, point.Y); got != grassType {
			return fmt.Errorf("forest cell %v = %d, want grass %d", point, got, grassType)
		}
	}
	return nil
}

func checkDungeonPreset(dg *dualgrid.DualGrid) error {
	floorType, floorOK := dg.GetMaterialType(dungeonFloorMaterialName)
	_, rockOK := dg.GetMaterialType(dungeonRockMaterialName)
	wallType, wallOK := dg.GetMaterialType(dungeonWallMaterialName)
	if !floorOK || !rockOK || !wallOK {
		return errors.New("dungeon material names are incomplete")
	}
	if dg.DefaultMaterial != wallType {
		return fmt.Errorf("default material = %d, want wall %d", dg.DefaultMaterial, wallType)
	}
	for i := range dg.Layers {
		want := dualgrid.Full
		if dualgrid.TileType(i) == wallType {
			want = dualgrid.TopEdge
		}
		if got := hotbarPreviewShape(i); got != want {
			return fmt.Errorf("hotbar slot %d preview = %s, want %s", i, got, want)
		}
	}
	tests := []struct {
		name string
		x    int
		y    int
		want dualgrid.TileType
	}{
		{name: "outer void wall", x: 0, y: 0, want: wallType},
		{name: "main room wall", x: 3, y: 3, want: wallType},
		{name: "main room floor", x: 4, y: 4, want: floorType},
		{name: "vertical corridor", x: 6, y: 2, want: floorType},
		{name: "horizontal corridor", x: 2, y: 6, want: floorType},
		{name: "corridor wall", x: 14, y: 5, want: wallType},
		{name: "far wall", x: 15, y: 15, want: wallType},
	}
	for _, tt := range tests {
		if got := dg.GetCell(tt.x, tt.y); got != tt.want {
			return fmt.Errorf("%s cell = %d, want %d", tt.name, got, tt.want)
		}
	}
	return nil
}

func checkCavePreset(dg *dualgrid.DualGrid) error {
	rockType, rockOK := dg.GetMaterialType(caveRockMaterialName)
	dirtType, dirtOK := dg.GetMaterialType(caveDirtMaterialName)
	wallType, wallOK := dg.GetMaterialType(caveRockWallMaterialName)
	voidType, voidOK := dg.GetMaterialType(caveVoidMaterialName)
	if !rockOK || !dirtOK || !wallOK || !voidOK {
		return errors.New("cave material names are incomplete")
	}
	if rockType != 0 || dirtType != 1 || wallType != 2 || voidType != 3 {
		return fmt.Errorf(
			"cave layer order = %d, %d, %d, %d; want 0, 1, 2, 3",
			rockType,
			dirtType,
			wallType,
			voidType,
		)
	}
	if dg.DefaultMaterial != wallType {
		return fmt.Errorf("cave default material = %d, want rock wall %d", dg.DefaultMaterial, wallType)
	}
	wall := dg.Layers[wallType]
	if wall.Height != 3*tileSize {
		return fmt.Errorf("cave wall height = %d, want %d", wall.Height, 3*tileSize)
	}
	if variants := len(wall.VariantMap[dualgrid.TopEdge]); variants != 5 {
		return fmt.Errorf("cave wall top-edge slots = %d, want 5", variants)
	}
	for i := range dg.Layers {
		want := dualgrid.Full
		if dualgrid.TileType(i) == wallType {
			want = dualgrid.TopEdge
		}
		if got := hotbarPreviewShape(i); got != want {
			return fmt.Errorf("cave hotbar slot %d preview = %s, want %s", i, got, want)
		}
	}
	tests := []struct {
		name string
		x    int
		y    int
		want dualgrid.TileType
	}{
		{name: "outer wall", x: 0, y: 0, want: wallType},
		{name: "main room dirt", x: 3, y: 3, want: dirtType},
		{name: "main room rock", x: 4, y: 4, want: rockType},
		{name: "vertical corridor", x: 6, y: 2, want: rockType},
		{name: "horizontal corridor", x: 2, y: 6, want: rockType},
		{name: "corridor dirt", x: 14, y: 5, want: dirtType},
		{name: "far wall", x: 15, y: 15, want: wallType},
	}
	for _, tt := range tests {
		if got := dg.GetCell(tt.x, tt.y); got != tt.want {
			return fmt.Errorf("cave %s cell = %d, want %d", tt.name, got, tt.want)
		}
	}
	return nil
}

func checkEditorMaterialRestoration(current *dualgrid.DualGrid) error {
	data, err := current.Marshal()
	if err != nil {
		return err
	}
	loaded, err := dualgrid.Unmarshal(data)
	if err != nil {
		return err
	}
	if err := restoreMaterials(loaded, current); err != nil {
		return err
	}
	if !slices.Equal(loaded.WorldGrid.Cells, current.WorldGrid.Cells) {
		return errors.New("restored grid cells differ from the saved grid")
	}
	for i, material := range loaded.Layers {
		if material.Texture != current.Layers[i].Texture {
			return fmt.Errorf("named material %d did not restore its texture", i)
		}
	}

	legacy, err := dualgrid.Unmarshal(data)
	if err != nil {
		return err
	}
	for i := range legacy.Layers {
		legacy.Layers[i].Name = ""
	}
	if err := restoreMaterials(legacy, current); err != nil {
		return fmt.Errorf("restore unnamed save: %w", err)
	}
	for i, material := range legacy.Layers {
		if material.Texture != current.Layers[i].Texture {
			return fmt.Errorf("unnamed material %d did not restore its texture", i)
		}
	}

	missing, err := dualgrid.Unmarshal(data)
	if err != nil {
		return err
	}
	missing.Layers[0].Name = "missing"
	if err := restoreMaterials(missing, current); err == nil {
		return errors.New("restoring an unknown material succeeded")
	}

	mismatched, err := dualgrid.Unmarshal(data)
	if err != nil {
		return err
	}
	mismatched.Layers = mismatched.Layers[:len(mismatched.Layers)-1]
	if err := restoreMaterials(mismatched, current); err == nil {
		return errors.New("restoring a mismatched material count succeeded")
	}
	return nil
}
