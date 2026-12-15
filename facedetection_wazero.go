package facedetection

import (
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed lib/facedetection.wasm
var wasmBinary []byte

// Matches highway/include/facedetect_hw.h in libfacedetection.
const (
	resultBufferSize = 0x9000
	maxFaces         = 1024
	faceSize         = 16 * 2 // 16 signed shorts, including one unused slot.
)

type wasmRuntime struct {
	runtime wazero.Runtime
	code    wazero.CompiledModule
}

// Compile once. Each instance needs its own memory for the CNN's workspaces.
var loadWasm = sync.OnceValues(func() (*wasmRuntime, error) {
	ctx := context.Background()
	r := wazero.NewRuntime(ctx)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		r.Close(ctx)
		return nil, fmt.Errorf("facedetection: initialize WASI: %w", err)
	}
	code, err := r.CompileModule(ctx, wasmBinary)
	if err != nil {
		r.Close(ctx)
		return nil, fmt.Errorf("facedetection: compile wasm: %w", err)
	}
	return &wasmRuntime{runtime: r, code: code}, nil
})

type wasmInstance struct {
	module api.Module
	malloc api.Function
	free   api.Function
	cnn    api.Function
}

func newWasmInstance() (*wasmInstance, error) {
	rt, err := loadWasm()
	if err != nil {
		return nil, err
	}
	// The library is a WASI reactor, with no _start entry point.
	config := wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize")
	mod, err := rt.runtime.InstantiateModule(context.Background(), rt.code, config)
	if err != nil {
		return nil, fmt.Errorf("facedetection: initialize wasm: %w", err)
	}
	w := &wasmInstance{
		module: mod,
		malloc: mod.ExportedFunction("malloc"),
		free:   mod.ExportedFunction("free"),
		cnn:    mod.ExportedFunction("facedetect_hw_cnn"),
	}
	if w.malloc == nil || w.free == nil || w.cnn == nil || mod.Memory() == nil {
		w.close()
		return nil, errors.New("facedetection: missing wasm export")
	}
	return w, nil
}

func (w *wasmInstance) close() error {
	return w.module.Close(context.Background())
}

func (w *wasmInstance) detect(img image.Image) (faces []Face, err error) {
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	// The model reports signed 16-bit coordinates.
	if bounds.Empty() || uint(width) > math.MaxInt16 || uint(height) > math.MaxInt16 {
		return nil, fmt.Errorf("facedetection: unsupported image size %dx%d", width, height)
	}
	// The first CNN stage pads each dimension to a multiple of 32 and
	// needs at least 80 bytes per padded pixel in wasm32 memory.
	paddedWidth, paddedHeight := (width+31)&^31, (height+31)&^31
	if paddedWidth*paddedHeight > math.MaxUint32/80 {
		return nil, fmt.Errorf("facedetection: image too large for wasm: %dx%d", width, height)
	}

	ctx := context.Background()
	stride := width * 3
	size := stride * height
	// One allocation holds the output buffer followed by tightly packed BGR.
	p, err := w.malloc.Call(ctx, uint64(resultBufferSize+size))
	if err != nil {
		return nil, fmt.Errorf("facedetection: malloc: %w", err)
	}
	ptr := p[0]
	if ptr == 0 {
		return nil, errors.New("facedetection: wasm allocation failed")
	}
	defer func() {
		if _, freeErr := w.free.Call(ctx, ptr); freeErr != nil && err == nil {
			faces = nil
			err = fmt.Errorf("facedetection: free: %w", freeErr)
		}
	}()

	pixels := ptr + resultBufferSize
	mem := w.module.Memory()
	dst, ok := mem.Read(uint32(pixels), uint32(size))
	if !ok {
		return nil, errors.New("facedetection: invalid wasm image buffer")
	}
	writeBGR(dst, img, bounds)

	result, err := w.cnn.Call(ctx, ptr, pixels, uint64(width), uint64(height), uint64(stride))
	if err != nil {
		return nil, fmt.Errorf("facedetection: facedetect_hw_cnn: %w", err)
	}
	// The call can grow memory, invalidating any earlier views.
	buf, ok := mem.Read(uint32(ptr), resultBufferSize)
	if !ok || result[0] != ptr {
		return nil, errors.New("facedetection: invalid wasm result buffer")
	}
	return decodeFaces(buf, bounds.Min)
}

// Write directly into guest memory. RGBA64At avoids allocating a color
// interface for each pixel of standard library images.
func writeBGR(dst []byte, img image.Image, bounds image.Rectangle) {
	rgba, ok := img.(image.RGBA64Image)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			var c color.RGBA64
			if ok {
				c = rgba.RGBA64At(x, y)
			} else {
				c = color.RGBA64Model.Convert(img.At(x, y)).(color.RGBA64)
			}
			dst[0], dst[1], dst[2] = byte(c.B>>8), byte(c.G>>8), byte(c.R>>8)
			dst = dst[3:]
		}
	}
}

func decodeFaces(buf []byte, origin image.Point) ([]Face, error) {
	if len(buf) < 4 {
		return nil, errors.New("facedetection: missing face count")
	}
	count := binary.LittleEndian.Uint32(buf)
	if count > maxFaces || len(buf)-4 < int(count)*faceSize {
		return nil, fmt.Errorf("facedetection: invalid face count %d", count)
	}
	buf = buf[4:]
	faces := make([]Face, count)
	for i := range faces {
		field := func(n int) int {
			return int(int16(binary.LittleEndian.Uint16(buf[2*n:])))
		}
		x, y := field(1), field(2)
		f := &faces[i]
		f.Confidence = field(0)
		f.Rect = image.Rect(x, y, x+field(3), y+field(4)).Add(origin)
		for j := range f.Landmarks {
			f.Landmarks[j] = image.Pt(field(5+2*j), field(6+2*j)).Add(origin)
		}
		buf = buf[faceSize:]
	}
	return faces, nil
}
