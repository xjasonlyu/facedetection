package facedetection

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
)

// Constants from facedetect_hw.h.
const (
	resultSize = 0x9000 // size of the result buffer
	maxFaces   = 1024   // maximum number of faces in it
)

// detector implements [Detector]. Its module type depends on the backend.
type detector struct {
	mod *module
}

// newDetector returns a new detector with its own instance of the module.
func newDetector() (Detector, error) {
	mod, err := newModule()
	if err != nil {
		return nil, fmt.Errorf("facedetection: %w", err)
	}
	return &detector{mod}, nil
}

func (d *detector) Detect(img image.Image) (faces []Face, err error) {
	if err := checkImage(img); err != nil {
		return nil, err
	}
	if d.mod.closed() {
		return nil, errors.New("facedetection: detector is closed")
	}

	defer func() {
		// Reading a malformed img can panic.
		if r := recover(); r != nil {
			err = fmt.Errorf("facedetection: panic: %v", r)
		}
		// The module may be in an inconsistent state, so do not reuse it.
		if err != nil {
			d.Close()
		}
	}()

	if faces, err = d.detect(img); err != nil {
		return nil, fmt.Errorf("facedetection: %w", err)
	}
	return faces, nil
}

func (d *detector) Close() error {
	return d.mod.close()
}

// detect calls facedetect_hw_cnn on img. On error, the caller must close the
// module to release the buffer, because calling free is not safe after a trap.
func (d *detector) detect(img image.Image) ([]Face, error) {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	size := width * height * 3

	// The buffer holds the result followed by the pixels.
	result, err := d.mod.malloc(uint32(resultSize + size))
	if err != nil {
		return nil, fmt.Errorf("malloc: %w", err)
	}
	if result == 0 {
		return nil, errors.New("malloc: out of memory")
	}
	pixels := result + resultSize

	// bgr is a view of the module's memory, not a copy.
	bgr, ok := d.mod.read(pixels, uint32(size))
	if !ok {
		return nil, errors.New("image buffer out of range")
	}
	writeBGR(bgr, img)

	if err := d.mod.facedetect(result, pixels, width, height, width*3); err != nil {
		return nil, fmt.Errorf("facedetect_hw_cnn: %w", err)
	}

	// buf is also a view, so parse it before calling free.
	buf, ok := d.mod.read(result, resultSize)
	if !ok {
		return nil, errors.New("result buffer out of range")
	}
	faces, err := parseFaces(buf, img.Bounds().Min)
	if err != nil {
		return nil, err
	}
	if err := d.mod.free(result); err != nil {
		return nil, fmt.Errorf("free: %w", err)
	}
	return faces, nil
}

// rawFace is the layout of a face in the result buffer.
type rawFace struct {
	Score      int16 // from 0 to 100
	X, Y, W, H int16
	Landmarks  [5]struct{ X, Y int16 }
	_          int16 // unused
}

// parseFaces parses the result buffer, which holds the number of faces followed
// by the faces. It adds origin to their coordinates.
func parseFaces(buf []byte, origin image.Point) ([]Face, error) {
	n := binary.LittleEndian.Uint32(buf)
	if n > maxFaces {
		return nil, fmt.Errorf("invalid number of faces: %d", n)
	}
	raw := make([]rawFace, n)
	if _, err := binary.Decode(buf[4:], binary.LittleEndian, raw); err != nil {
		return nil, err
	}

	faces := make([]Face, n)
	for i, r := range raw {
		f := &faces[i]
		f.Score = float64(r.Score) / 100
		f.Rect.Min = origin.Add(image.Pt(int(r.X), int(r.Y)))
		f.Rect.Max = f.Rect.Min.Add(image.Pt(int(r.W), int(r.H)))
		for j, p := range r.Landmarks {
			f.Landmarks[j] = origin.Add(image.Pt(int(p.X), int(p.Y)))
		}
	}
	return faces, nil
}
