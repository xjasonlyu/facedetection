package main

import (
	"errors"
	"image"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	pigo "github.com/esimov/pigo/pkg"
	"github.com/xjasonlyu/facedetection"
)

type detector interface {
	Detect(img *image.RGBA) ([]facedetection.Face, error)
}

type library struct {
	name string
	new  func() (detector, error)
}

var libraries = []library{
	{"libfacedetection", newNativeDetector},
	{"facedetection", newWasmDetector},
	{"pigo", func() (detector, error) { return pigoDetector{pigo.UnpackCascade()}, nil }},
	{baseline, func() (detector, error) { return noDetector{}, nil }},
}

// baseline shows how much memory the benchmark itself uses.
const baseline = "baseline"

type noDetector struct{}

func (noDetector) Detect(*image.RGBA) ([]facedetection.Face, error) { return nil, nil }

var loadNative = sync.OnceValues(func() (f func(result, bgr *byte, width, height, step int32) *int32, err error) {
	lib, err := purego.Dlopen("../lib/build/libfacedetection.so", purego.RTLD_NOW)
	if err != nil {
		return nil, err
	}
	purego.RegisterLibFunc(&f, lib, "facedetect_hw_cnn")
	return f, nil
})

// nativeDetector must stay on one thread, because the C++ library uses
// thread-local storage.
type nativeDetector struct {
	detect func(result, bgr *byte, width, height, step int32) *int32
	result [0x9000]byte
	bgr    []byte
}

func newNativeDetector() (detector, error) {
	detect, err := loadNative()
	return &nativeDetector{detect: detect}, err
}

func (d *nativeDetector) Detect(img *image.RGBA) ([]facedetection.Face, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if len(d.bgr) != w*h*3 {
		d.bgr = make([]byte, w*h*3)
	}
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

	n := *(*int32)(unsafe.Pointer(&d.result[0]))
	raw := unsafe.Slice((*[16]int16)(unsafe.Pointer(&d.result[4])), n)
	faces := make([]facedetection.Face, n)
	for i, r := range raw {
		f := &faces[i]
		f.Score = float64(r[0]) / 100
		f.Rect = image.Rect(int(r[1]), int(r[2]), int(r[1])+int(r[3]), int(r[2])+int(r[4]))
		for j := range f.Landmarks {
			f.Landmarks[j] = image.Pt(int(r[5+2*j]), int(r[6+2*j]))
		}
	}
	return faces, nil
}

type wasmDetector struct{ facedetection.Detector }

func newWasmDetector() (detector, error) {
	d, err := facedetection.New()
	return wasmDetector{d}, err
}

func (d wasmDetector) Detect(img *image.RGBA) ([]facedetection.Face, error) {
	return d.Detector.Detect(img)
}

// pigoDetector uses the parameters from pigo's README.
type pigoDetector struct{ *pigo.Pigo }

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
