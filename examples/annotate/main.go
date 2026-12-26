// Command annotate draws the faces and landmarks detected in a photo.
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

var (
	green  = color.RGBA{R: 34, G: 197, B: 94, A: 255}
	blue   = color.RGBA{R: 56, G: 182, B: 255, A: 255}
	yellow = color.RGBA{R: 250, G: 190, B: 30, A: 255}
	pink   = color.RGBA{R: 251, G: 113, B: 133, A: 255}

	// Eyes, nose tip, and mouth corners, in the order of Face.Landmarks.
	landmarkColors = [5]color.RGBA{blue, blue, yellow, pink, pink}
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 {
		log.Fatal("usage: annotate input.jpg output.jpg")
	}

	in, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	src, _, err := image.Decode(in)
	in.Close()
	if err != nil {
		log.Fatal(err)
	}
	faces, err := facedetection.Detect(src)
	if err != nil {
		log.Fatal(err)
	}

	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)
	fill := func(x0, y0, x1, y1 int, c color.Color) {
		draw.Draw(dst, image.Rect(x0, y0, x1, y1), image.NewUniform(c), image.Point{}, draw.Src)
	}

	w := 1 + b.Dx()/500 // line width
	for _, face := range faces {
		if face.Score > 0.5 { // skip likely false positives
			r := face.Rect
			fill(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w, green)
			fill(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y, green)
			fill(r.Min.X, r.Min.Y, r.Min.X+w, r.Max.Y, green)
			fill(r.Max.X-w, r.Min.Y, r.Max.X, r.Max.Y, green)
			for i, p := range face.Landmarks {
				fill(p.X-w, p.Y-w, p.X+w+1, p.Y+w+1, landmarkColors[i])
			}
		}
	}

	out, err := os.Create(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	if err := jpeg.Encode(out, dst, nil); err != nil {
		log.Fatal(err)
	}
	if err := out.Close(); err != nil {
		log.Fatal(err)
	}
}
