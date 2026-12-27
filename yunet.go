// Package yunet detects faces and facial landmarks using the [YuNet] model.
//
// It embeds a WebAssembly build of YuNet, so cgo is not required.
//
// [YuNet]: https://github.com/ShiqiYu/YuNet
package yunet

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
)

var (
	// ErrClosed is returned by [Detector.Detect] if the Detector is closed or was
	// not created by [New].
	ErrClosed = errors.New("yunet: detector is closed")

	// ErrEmptyImage is returned if the image is nil or has empty bounds.
	ErrEmptyImage = errors.New("yunet: empty image")

	// ErrImageTooLarge is returned if the image is wider or taller than 32767
	// pixels, or has more than about 33 megapixels.
	ErrImageTooLarge = errors.New("yunet: image too large")
)

// A Face is a face detected in an image. Its coordinates are in the coordinate
// space of the image and may lie outside the image bounds.
type Face struct {
	// Score is the confidence of the detection, in the range [0, 1].
	Score float64

	// Rect is the bounding box of the face.
	Rect image.Rectangle

	// Landmarks are the positions of the eyes, nose, and mouth corners.
	Landmarks Landmarks
}

// Landmarks holds the facial landmarks of a face. Right and left are the
// person's own, not the viewer's.
type Landmarks struct {
	RightEye   image.Point
	LeftEye    image.Point
	Nose       image.Point // tip of the nose
	MouthRight image.Point // right corner of the mouth
	MouthLeft  image.Point // left corner of the mouth
}

// Detect returns the faces in img in descending order of score. It returns an
// empty slice if there are none.
//
// It returns [ErrEmptyImage] if img is nil or empty, and [ErrImageTooLarge] if
// img is too large.
//
// Detect does not scale img, and its time and memory grow with the number of
// pixels. A 12-megapixel photo can take over a gigabyte, or several where the
// memory is on the Go heap, such as on 32-bit platforms. This may crash the
// process if it runs out of memory. Callers should scale down large images first.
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
		return ErrEmptyImage
	}
	size := img.Bounds().Size()
	// The module rounds each side up to a multiple of 32.
	pixels := ((size.X + 31) &^ 31) * ((size.Y + 31) &^ 31)
	// The results have 16-bit coordinates, and the module cannot allocate enough
	// memory for 1<<25 pixels or more.
	if size.X > math.MaxInt16 || size.Y > math.MaxInt16 || pixels >= 1<<25 {
		return fmt.Errorf("%w: %dx%d", ErrImageTooLarge, size.X, size.Y)
	}
	return nil
}

// writeBGR writes the pixels of img to dst as tightly packed BGR.
func writeBGR(dst []byte, img image.Image) {
	b := img.Bounds()
	writeRow := func(row []byte) {
		for i := 0; i < len(row); i += 4 {
			p := row[i : i+4 : i+4]
			dst[0], dst[1], dst[2] = p[2], p[1], p[0]
			dst = dst[3:]
		}
	}

	if rgba, ok := img.(*image.RGBA); ok {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			i := rgba.PixOffset(b.Min.X, y)
			writeRow(rgba.Pix[i : i+b.Dx()*4])
		}
		return
	}

	// Convert one row at a time to avoid copying the whole image.
	row := image.NewRGBA(image.Rect(0, 0, b.Dx(), 1))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		draw.Draw(row, row.Rect, img, image.Pt(b.Min.X, y), draw.Src)
		writeRow(row.Pix)
	}
}
