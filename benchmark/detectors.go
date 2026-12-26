package main

import (
	"encoding/binary"
	"errors"
	"image"
	"sync"

	"github.com/ebitengine/purego"
	pigo "github.com/esimov/pigo/pkg"
	"github.com/xjasonlyu/facedetection"
)

type detector interface {
	Detect(img *image.RGBA) ([]facedetection.Face, error)
	Close() error
}

type library struct {
	name string
	new  func() (detector, error)
}

var libraries = []library{
	{"facedetection", newWasmDetector},
	{"YuNet", newNativeDetector},
	{"pigo", func() (detector, error) { return pigoDetector{pigo.UnpackCascade()}, nil }},
	{baseline, func() (detector, error) { return noDetector{}, nil }},
}

// baseline shows how much memory the benchmark itself uses.
const baseline = "Baseline"

type noDetector struct{}

func (noDetector) Detect(*image.RGBA) ([]facedetection.Face, error) { return nil, nil }
func (noDetector) Close() error                                     { return nil }

const resultSize = 0x9000 // from facedetect_hw.h

type detectFunc func(result, bgr *byte, width, height, step int32) *int32

var loadNative = sync.OnceValues(func() (f detectFunc, err error) {
	lib, err := purego.Dlopen("../lib/build/libyunet.so", purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	purego.RegisterLibFunc(&f, lib, "facedetect_hw_cnn")
	return f, nil
})

// nativeDetector must stay on one thread, because the C++ library uses
// thread-local storage.
type nativeDetector struct {
	detect detectFunc
	result [resultSize]byte
	bgr    []byte
}

func newNativeDetector() (detector, error) {
	detect, err := loadNative()
	if err != nil {
		return nil, err
	}
	return &nativeDetector{detect: detect}, nil
}

func (*nativeDetector) Close() error { return nil }

// rawFace is the layout of a face in the result buffer.
type rawFace struct {
	Score      int16 // from 0 to 100
	X, Y, W, H int16
	Landmarks  struct {
		RightEye, LeftEye, Nose, MouthRight, MouthLeft rawPoint
	}
	_ int16 // unused
}

type rawPoint struct{ X, Y int16 }

func (d *nativeDetector) Detect(img *image.RGBA) ([]facedetection.Face, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	size := w * h * 3
	if cap(d.bgr) < size {
		d.bgr = make([]byte, size)
	}
	d.bgr = d.bgr[:size]
	dst := d.bgr
	for y := range h {
		row := img.Pix[y*img.Stride:][:w*4]
		for i := 0; i < len(row); i += 4 {
			p := row[i : i+4 : i+4]
			dst[0], dst[1], dst[2] = p[2], p[1], p[0]
			dst = dst[3:]
		}
	}

	res := d.detect(&d.result[0], &d.bgr[0], int32(w), int32(h), int32(w*3))
	if res == nil {
		return nil, errors.New("facedetect_hw_cnn failed")
	}

	n := binary.LittleEndian.Uint32(d.result[:])
	raw := make([]rawFace, n)
	if _, err := binary.Decode(d.result[4:], binary.LittleEndian, raw); err != nil {
		return nil, err
	}
	point := func(p rawPoint) image.Point { return image.Pt(int(p.X), int(p.Y)) }
	faces := make([]facedetection.Face, n)
	for i, r := range raw {
		f := &faces[i]
		f.Score = float64(r.Score) / 100
		f.Rect = image.Rect(int(r.X), int(r.Y), int(r.X)+int(r.W), int(r.Y)+int(r.H))
		f.Landmarks = facedetection.Landmarks{
			RightEye:   point(r.Landmarks.RightEye),
			LeftEye:    point(r.Landmarks.LeftEye),
			Nose:       point(r.Landmarks.Nose),
			MouthRight: point(r.Landmarks.MouthRight),
			MouthLeft:  point(r.Landmarks.MouthLeft),
		}
	}
	return faces, nil
}

type wasmDetector struct{ *facedetection.Detector }

func newWasmDetector() (detector, error) {
	d, err := facedetection.New()
	if err != nil {
		return nil, err
	}
	return wasmDetector{d}, nil
}

func (d wasmDetector) Detect(img *image.RGBA) ([]facedetection.Face, error) {
	return d.Detector.Detect(img)
}

// pigoDetector uses the parameters from pigo's README.
type pigoDetector struct{ *pigo.Pigo }

func (pigoDetector) Close() error { return nil }

func (d pigoDetector) Detect(img *image.RGBA) ([]facedetection.Face, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	dets := d.RunClassifier(&pigo.CascadeParams{
		MinSize:     20,
		MaxSize:     1000,
		ShiftFactor: 0.1,
		ScaleFactor: 1.1,
		ImageParams: pigo.ImageParams{
			Pixels: pigo.RgbToGrayscale(img),
			Rows:   h,
			Cols:   w,
			Dim:    w,
		},
	}, 0)
	dets = d.ClusterDetections(dets, 0.2)

	faces := make([]facedetection.Face, len(dets))
	for i, det := range dets {
		x, y := det.Col-det.Scale/2, det.Row-det.Scale/2
		faces[i].Score = float64(det.Q)
		faces[i].Rect = image.Rect(x, y, x+det.Scale, y+det.Scale)
	}
	return faces, nil
}
