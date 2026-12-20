package assets

import (
	"embed"
	"image"
	"image/draw"
	_ "image/png"
	"log"
	"strings"
)

type subImager interface {
	SubImage(r image.Rectangle) image.Image
}

//go:embed *.png
var fs embed.FS

var Images map[string]image.Image

func init() {
	Images = make(map[string]image.Image)
	entries, err := fs.ReadDir(".")
	if err != nil {
		log.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".png") {
			continue
		}
		f, err := fs.Open(entry.Name())
		if err != nil {
			log.Fatal(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			log.Fatal(err)
		}
		Images[strings.TrimSuffix(entry.Name(), ".png")] = img
	}
}

// TileStrip returns one image per horizontal tileSize cell of the named image.
func TileStrip(name string, tileSize int) []image.Image {
	img := Images[name]
	bounds := img.Bounds()
	textures := make([]image.Image, bounds.Dx()/tileSize)
	for i := range textures {
		x := bounds.Min.X + i*tileSize
		rect := image.Rect(
			x,
			bounds.Min.Y,
			x+tileSize,
			bounds.Min.Y+tileSize,
		)
		if sub, ok := img.(subImager); ok {
			textures[i] = sub.SubImage(rect)
			continue
		}
		cropped := image.NewRGBA(rect)
		draw.Draw(cropped, rect, img, rect.Min, draw.Src)
		textures[i] = cropped
	}
	return textures
}
