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
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// Layout of the result buffer: an int32 number of faces, followed by the faces
// as 16 int16 each. All values are little-endian.
const (
	resultSize = 0x9000
	maxFaces   = 1024
	headerSize = 4
	faceSize   = 16 * 2
)

//go:embed lib/facedetection.wasm
var wasmBinary []byte

// The runtime and the compiled module are shared by all calls, and are never
// closed. They are set by initWasm.
var (
	wasmOnce    sync.Once
	wasmRuntime wazero.Runtime
	wasmModule  wazero.CompiledModule
	wasmErr     error
)

func initWasm() {
	ctx := context.Background()
	r := wazero.NewRuntime(ctx)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		r.Close(ctx)
		wasmErr = fmt.Errorf("instantiate wasi: %w", err)
		return
	}
	m, err := r.CompileModule(ctx, wasmBinary)
	if err != nil {
		r.Close(ctx)
		wasmErr = fmt.Errorf("compile module: %w", err)
		return
	}
	wasmRuntime, wasmModule = r, m
}

// detect runs the detector on a tightly packed BGR image.
func detect(bgr []byte, width, height int) ([]Face, error) {
	wasmOnce.Do(initWasm)
	if wasmErr != nil {
		return nil, wasmErr
	}

	// An instance is not safe for concurrent use, and its memory never shrinks,
	// so each call gets its own. Being anonymous lets them coexist. The module is
	// a reactor: _initialize must run before any other function.
	ctx := context.Background()
	mod, err := wasmRuntime.InstantiateModule(ctx, wasmModule, wazero.NewModuleConfig().
		WithName("").
		WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("instantiate module: %w", err)
	}
	// This releases all of the instance's memory, so nothing needs to be freed.
	defer mod.Close(ctx)

	result, err := malloc(ctx, mod, resultSize)
	if err != nil {
		return nil, err
	}
	pixels, err := malloc(ctx, mod, len(bgr))
	if err != nil {
		return nil, err
	}
	if !mod.Memory().Write(pixels, bgr) {
		return nil, errors.New("write image: out of memory bounds")
	}

	_, err = mod.ExportedFunction("facedetect_hw_cnn").Call(ctx,
		api.EncodeU32(result),
		api.EncodeU32(pixels),
		api.EncodeI32(int32(width)),
		api.EncodeI32(int32(height)),
		api.EncodeI32(int32(width*3)))
	if err != nil {
		return nil, fmt.Errorf("detect faces: %w", err)
	}

	// buf is a view of the instance's memory, only valid until it is closed.
	buf, ok := mod.Memory().Read(result, resultSize)
	if !ok {
		return nil, errors.New("read result: out of memory bounds")
	}
	return parseFaces(buf)
}

// malloc allocates size bytes in the memory of mod.
func malloc(ctx context.Context, mod api.Module, size int) (uint32, error) {
	res, err := mod.ExportedFunction("malloc").Call(ctx, api.EncodeU32(uint32(size)))
	if err != nil {
		return 0, fmt.Errorf("allocate %d bytes: %w", size, err)
	}
	ptr := api.DecodeU32(res[0])
	if ptr == 0 {
		return 0, fmt.Errorf("allocate %d bytes: out of memory", size)
	}
	return ptr, nil
}

// parseFaces decodes the result buffer. The faces do not refer to buf.
func parseFaces(buf []byte) ([]Face, error) {
	n := int32(binary.LittleEndian.Uint32(buf))
	if n < 0 || n > maxFaces {
		return nil, fmt.Errorf("invalid number of faces: %d", n)
	}

	faces := make([]Face, n)
	for i := range faces {
		b := buf[headerSize+i*faceSize:]
		field := func(i int) int {
			return int(int16(binary.LittleEndian.Uint16(b[i*2:])))
		}

		f := &faces[i]
		f.Score = float64(field(0)) / 100
		f.Rect.Min = image.Pt(field(1), field(2))
		f.Rect.Max = f.Rect.Min.Add(image.Pt(field(3), field(4)))
		for j := range f.Landmarks {
			f.Landmarks[j] = image.Pt(field(5+j*2), field(6+j*2))
		}
	}
	return faces, nil
}
