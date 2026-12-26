package facedetection

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/xjasonlyu/facedetection/internal/allocator"
	"github.com/xjasonlyu/facedetection/internal/kernel"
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
	i32 := api.ValueTypeI32
	_, err := r.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithGoModuleFunction(api.GoModuleFunc(pointwise),
			[]api.ValueType{i32, i32, i32, i32, i32, i32, i32, i32, i32}, []api.ValueType{i32}).
		Export("pointwise").
		Instantiate(ctx)
	if err != nil {
		panic("facedetection: " + err.Error())
	}
	m, err := r.CompileModule(ctx, wasmBinary)
	if err != nil {
		panic("facedetection: " + err.Error())
	}
	return r, m
})

// pointwise implements HostPointwise in lib/wazero_kernels.cpp.
func pointwise(_ context.Context, mod api.Module, stack []uint64) {
	size := kernel.PointwiseSize{
		Pixels:      int(api.DecodeI32(stack[4])),
		InStep:      int(api.DecodeI32(stack[5])),
		Channels:    int(api.DecodeI32(stack[6])),
		OutChannels: int(api.DecodeI32(stack[7])),
	}
	relu := stack[8] != 0

	// The kernel checks the sizes, so give it all the memory after each pointer.
	mem := mod.Memory()
	var bufs [4][]byte
	for i := range bufs {
		ptr := api.DecodeU32(stack[i])
		var ok bool
		if bufs[i], ok = mem.Read(ptr, mem.Size()-ptr); !ok {
			stack[0] = 0
			return
		}
	}
	stack[0] = 0
	if kernel.Pointwise(bufs[0], bufs[1], bufs[2], bufs[3], size, relu) {
		stack[0] = 1
	}
}

// A Detector detects faces in images and reuses its memory between calls.
// Call [New] to create one.
//
// A Detector is not safe for concurrent use by multiple goroutines.
// Use one per goroutine instead.
type Detector struct {
	// mu serializes Detect and Close so a concurrent Close waits for Detect
	// to finish.
	mu         sync.Mutex
	mod        api.Module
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
		return nil, fmt.Errorf("facedetection: %w", err)
	}
	return &Detector{
		mod:        mod,
		malloc:     mod.ExportedFunction("malloc"),
		free:       mod.ExportedFunction("free"),
		facedetect: mod.ExportedFunction("facedetect_hw_cnn"),
	}, nil
}

// Detect returns the faces in img. See the function [Detect] for details.
//
// The Detector remains usable after [ErrEmptyImage] and [ErrImageTooLarge].
// After any other error, it is closed and the caller must create a new one.
// Calling Detect on a closed Detector returns [ErrClosed].
func (d *Detector) Detect(img image.Image) (faces []Face, err error) {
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
			err = fmt.Errorf("facedetection: panic: %v", r)
		}
		// The module may be in an inconsistent state, so do not reuse it.
		if err != nil {
			d.closeLocked()
		}
	}()

	if faces, err = d.detect(img); err != nil {
		return nil, fmt.Errorf("facedetection: %w", err)
	}
	return faces, nil
}

// Close releases the memory held by the Detector. After Close is called,
// [Detector.Detect] returns [ErrClosed]. It is safe to call Close more than once.
func (d *Detector) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.closeLocked()
}

func (d *Detector) closeLocked() error {
	if d.mod == nil {
		return nil
	}
	mod := d.mod
	d.mod = nil
	d.malloc = nil
	d.free = nil
	d.facedetect = nil
	return mod.Close(context.Background())
}

// detect calls facedetect_hw_cnn on img. On error, the caller must close the
// module to release the buffer, because calling free is not safe after a trap.
func (d *Detector) detect(img image.Image) ([]Face, error) {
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
