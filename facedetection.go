// Package facedetection detects faces in images.
//
// It runs libfacedetection, compiled to WebAssembly and embedded in the
// package, so it needs neither cgo nor any external files.
package facedetection

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"sync"
)

// maxSize is the largest supported image width and height, because the
// detector reports coordinates as int16.
const maxSize = math.MaxInt16

// Face is a detected face.
type Face struct {
	// Score is the confidence of the detection, from 0 to 1.
	Score float64

	// Rect is the bounding box of the face, in the coordinates of the image
	// passed to Detect. It may extend beyond the bounds of the image.
	Rect image.Rectangle

	// Landmarks are, in order, the right eye, the left eye, the tip of the
	// nose, the right corner of the mouth and the left corner of the mouth.
	// Right and left are those of the person, so the right eye of someone
	// facing the camera is on the left side of the image.
	//
	// They use the same coordinates as Rect, and may also be out of bounds.
	Landmarks [5]image.Point
}

// Detect returns the faces found in img, ordered by descending score. If there
// are none, it returns an empty slice and a nil error.
//
// It returns an error if img is empty, or if its width or height is greater
// than 32767 pixels.
//
// The image is not scaled down, so larger images are slower and take more
// memory: from tens of megabytes at 640x480 to about 2 GB at 12 megapixels.
// Images much larger than 25 megapixels exceed the 4 GB limit of WebAssembly,
// which is also an error. Callers should scale large images down first.
//
// Faces are not filtered by score either, and the list usually includes some
// doubtful ones. Callers should drop those that score too low for their use.
//
// Detect is safe for concurrent use. Each call uses its own memory, so callers
// may want to limit how many run at once. To process many images, reuse a
// [Detector] instead.
func Detect(img image.Image) ([]Face, error) {
	d, err := NewDetector()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return d.Detect(img)
}

// Detector detects faces like [Detect], but keeps its memory between calls,
// which makes them faster, mostly for small images. Create one with
// [NewDetector].
//
// A Detector is safe for concurrent use, but runs one call at a time. Use
// several to process images in parallel.
type Detector struct {
	mu       sync.Mutex
	instance *instance // nil if closed, or if the last call failed
	closed   bool
}

// NewDetector returns a new Detector. Callers must close it when they are done
// with it, because its memory is not garbage collected.
func NewDetector() (*Detector, error) {
	in, err := newInstance()
	if err != nil {
		return nil, fmt.Errorf("facedetection: %w", err)
	}
	return &Detector{instance: in}, nil
}

// Detect returns the faces found in img. The results, errors and limits are
// those of the function [Detect]. It also returns an error if d is closed.
//
// The memory that d keeps is what its largest image needed. After an error, d
// can still be used.
func (d *Detector) Detect(img image.Image) ([]Face, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.closed {
		return nil, errors.New("facedetection: detector is closed")
	}
	if img == nil || img.Bounds().Empty() {
		return nil, errors.New("facedetection: empty image")
	}
	b := img.Bounds()
	if b.Dx() > maxSize || b.Dy() > maxSize {
		return nil, fmt.Errorf("facedetection: image size %dx%d exceeds %dx%d", b.Dx(), b.Dy(), maxSize, maxSize)
	}

	if d.instance == nil {
		in, err := newInstance()
		if err != nil {
			return nil, fmt.Errorf("facedetection: %w", err)
		}
		d.instance = in
	}
	faces, err := d.instance.detect(toBGR(img), b.Dx(), b.Dy())
	if err != nil {
		// The instance is in an unknown state, and may hold gigabytes of memory
		// if it ran out of it. Drop it, and let the next call create another.
		d.instance.close()
		d.instance = nil
		return nil, fmt.Errorf("facedetection: %w", err)
	}

	// The detector sees an image whose origin is (0, 0).
	for i := range faces {
		f := &faces[i]
		f.Rect = f.Rect.Add(b.Min)
		for j := range f.Landmarks {
			f.Landmarks[j] = f.Landmarks[j].Add(b.Min)
		}
	}
	return faces, nil
}

// Close releases the memory of d, after waiting for any running call. Closing
// d again does nothing.
func (d *Detector) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.closed = true
	if d.instance == nil {
		return nil
	}
	err := d.instance.close()
	d.instance = nil
	if err != nil {
		return fmt.Errorf("facedetection: %w", err)
	}
	return nil
}

// toBGR returns the pixels of img as tightly packed 8-bit BGR.
func toBGR(img image.Image) []byte {
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)

	// The stride of a new RGBA image is exactly 4 * width, so there is no
	// padding to skip between rows.
	bgr := make([]byte, len(rgba.Pix)/4*3)
	for i, j := 0, 0; i < len(rgba.Pix); i, j = i+4, j+3 {
		bgr[j+0] = rgba.Pix[i+2]
		bgr[j+1] = rgba.Pix[i+1]
		bgr[j+2] = rgba.Pix[i+0]
	}
	return bgr
}
