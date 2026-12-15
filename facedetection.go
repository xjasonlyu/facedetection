// Package facedetection detects faces and facial landmarks in Go images using
// the embedded libfacedetection model. It does not require cgo.
package facedetection

import (
	"errors"
	"image"
	"sync"
)

// Face describes a detection in the coordinate system of the input image.
// The rectangle and landmarks can extend beyond the image bounds.
type Face struct {
	Rect       image.Rectangle
	Confidence int // Confidence as a percentage, from 0 to 100.

	// Landmarks are the two eyes, nose, and two mouth corners, in that
	// order. Each pair is ordered from the viewer's left to right.
	Landmarks [5]image.Point
}

// Detect returns faces in decreasing order of confidence. It returns an empty
// slice if no faces are found. For repeated calls, reuse a [Detector].
func Detect(img image.Image) ([]Face, error) {
	d, err := NewDetector()
	if err != nil {
		return nil, err
	}
	defer d.Close()
	return d.Detect(img)
}

// Detector reuses the model's working memory across images. Create one with
// [NewDetector]. Calls on the same detector are serialized. Use separate
// detectors for parallel work.
type Detector struct {
	mu   sync.Mutex
	wasm *wasmInstance
}

// NewDetector creates a detector. Call [Detector.Close] when finished.
func NewDetector() (*Detector, error) {
	wasm, err := newWasmInstance()
	if err != nil {
		return nil, err
	}
	return &Detector{wasm: wasm}, nil
}

// Detect returns the faces in img in decreasing order of confidence.
// It returns an error if img is nil, empty, or too large for the model,
// or if the detector has been closed.
func (d *Detector) Detect(img image.Image) ([]Face, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.wasm == nil {
		return nil, errors.New("facedetection: detector is closed")
	}
	if img == nil {
		return nil, errors.New("facedetection: nil image")
	}
	return d.wasm.detect(img)
}

// Close releases the detector's working memory. It is safe to call repeatedly.
func (d *Detector) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.wasm == nil {
		return nil
	}
	err := d.wasm.close()
	d.wasm = nil
	return err
}
