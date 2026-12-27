package yunet

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"runtime"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/xjasonlyu/yunet/internal/allocator"
)

//go:embed lib/yunet.wasm
var wasmBinary []byte

// Constants from facedetect_hw.h.
const (
	resultBufSize = 0x9000 // size of the result buffer
	maxFaces      = 1024   // maximum number of faces in it
)

// loadWasm returns the runtime and the compiled module, which all detectors
// share. They are created on first use and never closed.
var loadWasm = sync.OnceValues(func() (wazero.Runtime, wazero.CompiledModule) {
	ctx := context.Background()
	r := wazero.NewRuntimeWithConfig(ctx,
		wazero.NewRuntimeConfig().WithDebugInfoEnabled(false))
	m, err := r.CompileModule(ctx, wasmBinary)
	if err != nil {
		panic("yunet: " + err.Error())
	}
	return r, m
})

// A Detector detects faces in images and reuses its memory between calls.
// Call [New] to create one.
//
// A Detector is not safe for concurrent use by multiple goroutines.
// Use one per goroutine instead.
type Detector struct {
	// The state is behind a pointer so that copies share it and its cleanup.
	*detector
}

type detector struct {
	// mu serializes Detect and Close so a concurrent Close waits for Detect
	// to finish. It guards the fields below.
	mu sync.Mutex

	mod     api.Module
	cleanup runtime.Cleanup

	malloc     api.Function
	free       api.Function
	facedetect api.Function
}

// New returns a new [Detector].
//
// It is the caller's responsibility to call [Detector.Close] when done. On most
// 64-bit platforms, the memory of a Detector is not on the Go heap, so it does
// not count toward GOMEMLIMIT or appear in heap profiles.
//
// New panics if the embedded WebAssembly module cannot be compiled.
func New() (*Detector, error) {
	r, m := loadWasm()
	// Each detector gets its own module instance; the runtime keeps a reference
	// until it is closed. The module is a WASI reactor, so _initialize must run
	// before any export.
	config := wazero.NewModuleConfig().
		WithName("").
		WithStartFunctions("_initialize")
	ctx := experimental.WithMemoryAllocator(context.Background(), allocator.New())
	mod, err := r.InstantiateModule(ctx, m, config)
	if err != nil {
		return nil, fmt.Errorf("yunet: %w", err)
	}
	d := &detector{
		mod:        mod,
		malloc:     mod.ExportedFunction("malloc"),
		free:       mod.ExportedFunction("free"),
		facedetect: mod.ExportedFunction("facedetect_hw_cnn"),
	}
	// Close the module if the caller drops the Detector without calling Close.
	d.cleanup = runtime.AddCleanup(d, func(mod api.Module) {
		mod.Close(context.Background())
	}, mod)
	return &Detector{d}, nil
}

// Detect returns the faces in img. See the function [Detect] for details.
//
// The Detector remains usable after [ErrEmptyImage] and [ErrImageTooLarge].
// After any other error, it is closed and the caller must create a new one.
// Calling Detect on a closed Detector returns [ErrClosed].
func (d *Detector) Detect(img image.Image) ([]Face, error) {
	if d.detector == nil {
		return nil, ErrClosed
	}
	return d.detector.detect(img)
}

// Close releases the memory held by the Detector. After Close is called,
// [Detector.Detect] returns [ErrClosed]. It is safe to call Close more than once.
func (d *Detector) Close() error {
	if d.detector == nil {
		return nil
	}
	return d.detector.close()
}

func (d *detector) detect(img image.Image) (faces []Face, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.mod == nil {
		return nil, ErrClosed
	}
	if err := checkImage(img); err != nil {
		return nil, err
	}

	defer func() {
		// Reading a malformed img can panic.
		if r := recover(); r != nil {
			err = fmt.Errorf("yunet: panic: %v", r)
		}
		// The module may be in an inconsistent state, so do not reuse it.
		if err != nil {
			d.closeLocked()
		}
	}()

	if faces, err = d.detectLocked(img); err != nil {
		return nil, fmt.Errorf("yunet: %w", err)
	}
	return faces, nil
}

func (d *detector) close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closeLocked()
}

func (d *detector) closeLocked() error {
	if d.mod == nil {
		return nil
	}
	d.cleanup.Stop()
	mod := d.mod
	d.mod = nil
	d.malloc = nil
	d.free = nil
	d.facedetect = nil
	return mod.Close(context.Background())
}

// detectLocked calls facedetect_hw_cnn on img. On error, the caller must close
// the module to release the buffer, because free is not safe after a trap.
func (d *detector) detectLocked(img image.Image) ([]Face, error) {
	ctx := context.Background()
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	size := uint64(width) * uint64(height) * 3

	// The buffer holds the result followed by the pixels.
	res, err := d.malloc.Call(ctx, resultBufSize+size)
	if err != nil {
		return nil, fmt.Errorf("malloc: %w", err)
	}
	resultPtr := uint32(res[0])
	if resultPtr == 0 {
		return nil, errors.New("malloc: out of memory")
	}
	pixelsPtr := resultPtr + resultBufSize

	// bgr is a view of the module's memory, not a copy.
	bgr, ok := d.mod.Memory().Read(pixelsPtr, uint32(size))
	if !ok {
		return nil, errors.New("image buffer out of range")
	}
	writeBGR(bgr, img)

	_, err = d.facedetect.Call(ctx,
		uint64(resultPtr), uint64(pixelsPtr), uint64(width), uint64(height), uint64(width*3))
	if err != nil {
		return nil, fmt.Errorf("facedetect_hw_cnn: %w", err)
	}

	// buf is also a view, so parse it before calling free.
	buf, ok := d.mod.Memory().Read(resultPtr, resultBufSize)
	if !ok {
		return nil, errors.New("result buffer out of range")
	}
	faces, err := parseFaces(buf, img.Bounds().Min)
	if err != nil {
		return nil, err
	}
	if _, err := d.free.Call(ctx, uint64(resultPtr)); err != nil {
		return nil, fmt.Errorf("free: %w", err)
	}
	return faces, nil
}

type rawPoint struct{ X, Y int16 }

func (p rawPoint) pt() image.Point { return image.Pt(int(p.X), int(p.Y)) }

// rawFace is the layout of a face in the result buffer.
type rawFace struct {
	Score      int16 // from 0 to 100
	X, Y, W, H int16
	Landmarks  [5]rawPoint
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
		f.Landmarks = Landmarks{
			RightEye:         origin.Add(r.Landmarks[0].pt()),
			LeftEye:          origin.Add(r.Landmarks[1].pt()),
			NoseTip:          origin.Add(r.Landmarks[2].pt()),
			RightMouthCorner: origin.Add(r.Landmarks[3].pt()),
			LeftMouthCorner:  origin.Add(r.Landmarks[4].pt()),
		}
	}
	return faces, nil
}
