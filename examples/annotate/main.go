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

	"github.com/xjasonlyu/yunet"
)

var (
	red   = color.RGBA{R: 255, A: 255}
	green = color.RGBA{G: 255, A: 255}
	blue  = color.RGBA{B: 255, A: 255}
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
	faces, err := yunet.Detect(src)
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
	dot := func(p image.Point, c color.Color) {
		fill(p.X-w, p.Y-w, p.X+w+1, p.Y+w+1, c)
	}
	for _, face := range faces {
		if face.Score > 0.5 { // skip likely false positives
			r := face.Rect
			fill(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+w, green)
			fill(r.Min.X, r.Max.Y-w, r.Max.X, r.Max.Y, green)
			fill(r.Min.X, r.Min.Y, r.Min.X+w, r.Max.Y, green)
			fill(r.Max.X-w, r.Min.Y, r.Max.X, r.Max.Y, green)
			lm := face.Landmarks
			dot(lm.RightEye, blue)
			dot(lm.LeftEye, blue)
			dot(lm.NoseTip, red)
			dot(lm.RightMouthCorner, red)
			dot(lm.LeftMouthCorner, red)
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
