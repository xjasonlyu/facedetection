// Package facedetection detects faces in images using [libfacedetection].
//
// The library is compiled to WebAssembly and embedded, so cgo is not required.
//
// [libfacedetection]: https://github.com/ShiqiYu/libfacedetection
package facedetection

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
)

// A Face is a face detected in an image. Its coordinates are in the coordinate
// space of the image and may lie outside the image bounds.
type Face struct {
	// Score is the confidence of the detection, in the range [0, 1].
	Score float64

	// Rect is the bounding box of the face.
	Rect image.Rectangle

	// Landmarks are the right eye, left eye, nose tip, right mouth corner, and
	// left mouth corner, in that order. Right and left are the person's own.
	Landmarks [5]image.Point
}

// A Detector detects faces in images. It reuses its memory between calls.
//
// A Detector is not safe for concurrent use by multiple goroutines.
// Use one Detector per goroutine instead.
type Detector interface {
	// Detect returns the faces in img. See the function [Detect] for details.
	//
	// If img is empty or its width or height exceeds 32767 pixels, Detect
	// returns an error and the Detector remains usable. After any other error,
	// the Detector is closed and the caller must create a new one.
	Detect(img image.Image) ([]Face, error)

	// Close releases the memory held by the Detector. After Close is called,
	// Detect returns an error. It is safe to call Close more than once.
	Close() error
}

// New returns a new [Detector].
//
// It is the caller's responsibility to call [Detector.Close] when done. On most
// 64-bit platforms, the memory of a Detector is not on the Go heap, so it does
// not count towards GOMEMLIMIT or appear in heap profiles.
//
// New panics if the embedded WebAssembly module cannot be compiled.
func New() (Detector, error) {
	return newDetector()
}

// Detect returns the faces in img in descending order of score. It returns an
// empty slice if there are none.
//
// It returns an error if img is empty, or wider or taller than 32767 pixels.
//
// Detect does not scale img, and its time and memory grow with the number of
// pixels. A 12-megapixel photo can take over a gigabyte, or several where the
// memory is on the Go heap, such as on Windows and 32-bit platforms. This may
// crash the process if it runs out of memory. Images larger than about 33
// megapixels return an error. Callers should scale down large images first.
//
// The results include faces with scores as low as 0.2, many of which are false
// positives. Callers should discard those below a threshold of their choice.
//
// Transparent pixels are treated as black, which can hide faces. Callers should
// draw such images over a suitable background first.
//
// Detect is safe for concurrent use by multiple goroutines.
func Detect(img image.Image) ([]Face, error) {
	d, err := New()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return d.Detect(img)
}

// checkImage returns an error if img is empty or too large.
func checkImage(img image.Image) error {
	if img == nil || img.Bounds().Empty() {
		return errors.New("facedetection: empty image")
	}
	// The results have 16-bit coordinates.
	if size := img.Bounds().Size(); size.X > math.MaxInt16 || size.Y > math.MaxInt16 {
		return fmt.Errorf("facedetection: image too large: %dx%d", size.X, size.Y)
	}
	return nil
}

// writeBGR writes the pixels of img to dst as tightly packed BGR.
func writeBGR(dst []byte, img image.Image) {
	b := img.Bounds()
	// Convert one row at a time to avoid copying the whole image.
	row := image.NewRGBA(image.Rect(0, 0, b.Dx(), 1))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		draw.Draw(row, row.Rect, img, image.Pt(b.Min.X, y), draw.Src)
		for i := 0; i < len(row.Pix); i += 4 {
			p := row.Pix[i : i+4 : i+4]
			dst[0], dst[1], dst[2] = p[2], p[1], p[0]
			dst = dst[3:]
		}
	}
}
