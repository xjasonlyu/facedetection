// Command annotate draws the faces and landmarks detected in a photo.
//
// Usage:
//
//	go run ./examples/annotate input.jpg output.jpg
//
// The input can be a JPEG or PNG image, and the output is always a JPEG image.
// EXIF orientation is ignored, so rotate and scale down phone photos first.
package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"log"
	"os"

	"github.com/xjasonlyu/facedetection"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: annotate input.jpg output.jpg")
	}

	in, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer in.Close()

	src, _, err := image.Decode(in)
	if err != nil {
		log.Fatal(err)
	}
	faces, err := facedetection.Detect(src)
	if err != nil {
		log.Fatal(err)
	}

	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Rect, src, img.Rect.Min, draw.Src)
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(c), image.Point{}, draw.Src)
	}

	green, red := color.RGBA{G: 255, A: 255}, color.RGBA{R: 255, A: 255}
	w := 1 + img.Rect.Dx()/500 // line width
	for _, face := range faces {
		if face.Score <= 0.5 { // skip likely false positives
			continue
		}
		p, q := face.Rect.Min, face.Rect.Max
		fill(p.X, p.Y, q.X, p.Y+w, green) // top
		fill(p.X, q.Y-w, q.X, q.Y, green) // bottom
		fill(p.X, p.Y, p.X+w, q.Y, green) // left
		fill(q.X-w, p.Y, q.X, q.Y, green) // right
		for _, p := range face.Landmarks {
			fill(p.X-w, p.Y-w, p.X+w+1, p.Y+w+1, red)
		}
	}

	out, err := os.Create(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	if err := jpeg.Encode(out, img, nil); err != nil {
		log.Fatal(err)
	}
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
}
