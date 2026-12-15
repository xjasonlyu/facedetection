package facedetection

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// These are defined in facedetect_hw.h.
const (
	resultSize = 0x9000 // size of the result buffer
	maxFaces   = 1024   // maximum number of faces in it
)

//go:embed lib/facedetection.wasm
var wasmBinary []byte

// loadWasm returns the runtime and the compiled module, which all detectors
// share. They are created on first use, and never closed.
var loadWasm = sync.OnceValues(func() (wazero.Runtime, wazero.CompiledModule) {
	ctx := context.Background()
	r := wazero.NewRuntime(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, r)
	m, err := r.CompileModule(ctx, wasmBinary)
	if err != nil {
		panic("facedetection: " + err.Error())
	}
	return r, m
})

// newModule returns a new instance of the module. It must be closed, because
// the runtime keeps a reference to it.
func newModule() api.Module {
	r, m := loadWasm()
	// Without a name, there can be many instances. The module is a WASI reactor,
	// so _initialize must run before any other function.
	config := wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize")
	mod, err := r.InstantiateModule(context.Background(), m, config)
	if err != nil {
		panic("facedetection: " + err.Error())
	}
	return mod
}

// detector implements [Detector].
type detector struct {
	mu  sync.Mutex // mod is not safe for concurrent use
	mod api.Module
}

func (d *detector) Detect(img image.Image) ([]Face, error) {
	if img == nil || img.Bounds().Empty() {
		return nil, errors.New("facedetection: empty image")
	}
	// The results are 16-bit integers.
	if size := img.Bounds().Size(); size.X > math.MaxInt16 || size.Y > math.MaxInt16 {
		return nil, fmt.Errorf("facedetection: image too large: %dx%d", size.X, size.Y)
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.mod.IsClosed() {
		return nil, errors.New("facedetection: detector is closed")
	}
	faces, err := d.detect(img)
	if err != nil {
		// The module may be in an inconsistent state, or hold gigabytes of
		// memory if it ran out of it, so replace it.
		d.mod.Close(context.Background())
		d.mod = newModule()
		return nil, fmt.Errorf("facedetection: %w", err)
	}
	return faces, nil
}

func (d *detector) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.mod.Close(context.Background())
}

// detect calls facedetect_hw_cnn on img. After an error, the module must be
// closed, which also releases the buffer: it is not safe to call free then.
func (d *detector) detect(img image.Image) ([]Face, error) {
	// The buffer holds the result, followed by the pixels.
	bgr := toBGR(img)
	result, err := d.malloc(resultSize + len(bgr))
	if err != nil {
		return nil, err
	}
	pixels := result + resultSize
	if !d.mod.Memory().Write(pixels, bgr) {
		return nil, errors.New("image buffer out of range")
	}

	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	_, err = d.mod.ExportedFunction("facedetect_hw_cnn").Call(context.Background(),
		uint64(result), uint64(pixels), uint64(width), uint64(height), uint64(width*3))
	if err != nil {
		return nil, fmt.Errorf("facedetect_hw_cnn: %w", err)
	}

	// buf refers to the memory of the module, so parse it before freeing it.
	buf, ok := d.mod.Memory().Read(result, resultSize)
	if !ok {
		return nil, errors.New("result buffer out of range")
	}
	faces, err := parseFaces(buf, img.Bounds().Min)
	if err != nil {
		return nil, err
	}
	if err := d.free(result); err != nil {
		return nil, err
	}
	return faces, nil
}

// malloc allocates n bytes in the memory of the module.
func (d *detector) malloc(n int) (uint32, error) {
	res, err := d.mod.ExportedFunction("malloc").Call(context.Background(), uint64(n))
	if err != nil {
		return 0, fmt.Errorf("malloc: %w", err)
	}
	if res[0] == 0 {
		return 0, errors.New("malloc: out of memory")
	}
	return uint32(res[0]), nil
}

// free frees the memory at ptr, which malloc returned.
func (d *detector) free(ptr uint32) error {
	if _, err := d.mod.ExportedFunction("free").Call(context.Background(), uint64(ptr)); err != nil {
		return fmt.Errorf("free: %w", err)
	}
	return nil
}

// rawFace is the layout of a face in the result buffer.
type rawFace struct {
	Score      int16 // from 0 to 100
	X, Y, W, H int16
	Landmarks  [5]struct{ X, Y int16 }
	_          int16
}

// parseFaces parses the result buffer, which is the number of faces followed by
// the faces. Their coordinates are relative to origin.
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
