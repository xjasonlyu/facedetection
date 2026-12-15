// Package facedetection detects faces in images.
//
// It runs the libfacedetection library, compiled to WebAssembly and embedded in
// the package, so it does not need cgo.
package facedetection

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
)

// A Face is a face detected in an image.
//
// Its coordinates are those of the image, and may be out of its bounds.
type Face struct {
	// Score is the confidence of the detection, from 0 to 1.
	Score float64

	// Rect is the bounding box of the face.
	Rect image.Rectangle

	// Landmarks are the right eye, left eye, nose tip, right mouth corner and
	// left mouth corner, in this order. Right and left are the person's own:
	// the right eye of someone facing the camera is on the left of the image.
	Landmarks [5]image.Point
}

// A Detector detects faces in images. It keeps its memory between calls, which
// makes it faster than the function [Detect] for many images.
//
// A Detector is not safe for concurrent use by multiple goroutines. To process
// images in parallel, use one Detector per goroutine.
type Detector interface {
	// Detect is like the function [Detect], but reuses the memory of the
	// Detector, which grows to what the largest image needs.
	//
	// If the detection fails, for example because img needs too much memory,
	// Detect closes the Detector, and all later calls return an error. The
	// caller must then create a new one. Images that are empty, or more than
	// 32767 pixels wide or high, are also errors, but do not close it.
	Detect(img image.Image) ([]Face, error)

	// Close releases the memory of the Detector, which cannot be used anymore.
	// Closing a Detector more than once has no effect.
	Close() error
}

// New returns a new [Detector]. The caller must close it when done, because its
// memory is not garbage collected.
//
// New panics if the embedded WebAssembly module cannot be compiled.
func New() (Detector, error) {
	return newDetector()
}

// Detect returns the faces in img, in descending order of score. If there are
// none, it returns an empty slice.
//
// It returns an error if img is empty, or is more than 32767 pixels wide or
// high.
//
// Detect does not scale img down, so large images are slower and take more
// memory: about 60 MB for 640x480 pixels, and 2 GB for 4000x3000. Images much
// larger than 25 megapixels need more than the 4 GB that WebAssembly can
// address, which is an error.
//
// Detect does not filter faces by score either, and often returns some that are
// doubtful. The caller should ignore those that score too low.
//
// Detect is safe for concurrent use by multiple goroutines. Each call uses its
// own memory. To process many images, use a [Detector].
func Detect(img image.Image) ([]Face, error) {
	d, err := New()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return d.Detect(img)
}

// checkImage returns an error if img is empty, or is too large for the 16-bit
// coordinates of the results.
func checkImage(img image.Image) error {
	if img == nil || img.Bounds().Empty() {
		return errors.New("facedetection: empty image")
	}
	if size := img.Bounds().Size(); size.X > math.MaxInt16 || size.Y > math.MaxInt16 {
		return fmt.Errorf("facedetection: image too large: %dx%d", size.X, size.Y)
	}
	return nil
}

// toBGR returns the pixels of img in BGR order, without padding between rows.
func toBGR(img image.Image) []byte {
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)

	bgr := make([]byte, 0, len(rgba.Pix)/4*3)
	for i := 0; i < len(rgba.Pix); i += 4 {
		p := rgba.Pix[i : i+4 : i+4]
		bgr = append(bgr, p[2], p[1], p[0])
	}
	return bgr
}
