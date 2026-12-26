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

var (
	green  = color.RGBA{34, 197, 94, 255}
	blue   = color.RGBA{56, 189, 248, 255}
	yellow = color.RGBA{250, 204, 21, 255}
	pink   = color.RGBA{251, 113, 133, 255}
)

// landmarkColors has the same order as [facedetection.Face.Landmarks].
var landmarkColors = [5]color.RGBA{
	blue,   // right eye
	blue,   // left eye
	yellow, // nose tip
	pink,   // right mouth corner
	pink,   // left mouth corner
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 3 {
		log.Fatal("usage: annotate input.jpg output.jpg")
	}
	if err := annotate(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}

func annotate(input, output string) error {
	in, err := os.Open(input)
	if err != nil {
		return err
	}
	defer in.Close()

	img, _, err := image.Decode(in)
	if err != nil {
		return err
	}
	faces, err := facedetection.Detect(img)
	if err != nil {
		return err
	}

	// Decoded images may be read-only, so draw on a copy.
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Rect, img, dst.Rect.Min, draw.Src)
	width := max(1, max(dst.Rect.Dx(), dst.Rect.Dy())/400)
	for _, face := range faces {
		if face.Score <= 0.5 { // skip likely false positives
			continue
		}
		drawBox(dst, face.Rect, width, green)
		for i, p := range face.Landmarks {
			drawDot(dst, p, width+1, landmarkColors[i])
		}
	}

	out, err := os.Create(output)
	if err != nil {
		return err
	}
	defer out.Close()
	if err := jpeg.Encode(out, dst, nil); err != nil {
		return err
	}
	return out.Close()
}

// drawBox draws the outline of r with lines of the given width.
func drawBox(dst draw.Image, r image.Rectangle, width int, c color.Color) {
	for _, side := range []image.Rectangle{
		image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+width), // top
		image.Rect(r.Min.X, r.Max.Y-width, r.Max.X, r.Max.Y), // bottom
		image.Rect(r.Min.X, r.Min.Y, r.Min.X+width, r.Max.Y), // left
		image.Rect(r.Max.X-width, r.Min.Y, r.Max.X, r.Max.Y), // right
	} {
		draw.Draw(dst, side, image.NewUniform(c), image.Point{}, draw.Src)
	}
}

// drawDot draws a filled circle centered on p.
func drawDot(dst draw.Image, p image.Point, radius int, c color.Color) {
	for y := -radius; y <= radius; y++ {
		for x := -radius; x <= radius; x++ {
			if x*x+y*y <= radius*radius {
				dst.Set(p.X+x, p.Y+y, c)
			}
		}
	}
}
