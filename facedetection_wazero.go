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

// instance is an instance of the module. It is not safe for concurrent use, and
// its memory never shrinks. It must be closed, because the runtime refers to it.
type instance struct {
	mod api.Module
}

func newInstance() (*instance, error) {
	wasmOnce.Do(initWasm)
	if wasmErr != nil {
		return nil, wasmErr
	}

	// Being anonymous lets instances coexist. The module is a reactor:
	// _initialize must run before any other function.
	mod, err := wasmRuntime.InstantiateModule(context.Background(), wasmModule, wazero.NewModuleConfig().
		WithName("").
		WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("instantiate module: %w", err)
	}
	return &instance{mod: mod}, nil
}

// close releases all of the memory of the instance.
func (in *instance) close() error {
	return in.mod.Close(context.Background())
}

// detect runs the detector on a tightly packed BGR image.
//
// The instance must be closed after an error. That also releases the buffers,
// which are only freed on success: free is not safe to call after a trap.
func (in *instance) detect(bgr []byte, width, height int) ([]Face, error) {
	result, err := in.malloc(resultSize)
	if err != nil {
		return nil, err
	}
	pixels, err := in.malloc(len(bgr))
	if err != nil {
		return nil, err
	}
	if !in.mod.Memory().Write(pixels, bgr) {
		return nil, errors.New("write image: out of memory bounds")
	}

	_, err = in.mod.ExportedFunction("facedetect_hw_cnn").Call(context.Background(),
		api.EncodeU32(result),
		api.EncodeU32(pixels),
		api.EncodeI32(int32(width)),
		api.EncodeI32(int32(height)),
		api.EncodeI32(int32(width*3)))
	if err != nil {
		return nil, fmt.Errorf("detect faces: %w", err)
	}

	// buf is a view of the instance's memory, so parse it before freeing.
	buf, ok := in.mod.Memory().Read(result, resultSize)
	if !ok {
		return nil, errors.New("read result: out of memory bounds")
	}
	faces, err := parseFaces(buf)
	if err != nil {
		return nil, err
	}

	if err := in.free(pixels); err != nil {
		return nil, err
	}
	if err := in.free(result); err != nil {
		return nil, err
	}
	return faces, nil
}

// malloc allocates size bytes in the memory of the instance.
func (in *instance) malloc(size int) (uint32, error) {
	res, err := in.mod.ExportedFunction("malloc").Call(context.Background(), api.EncodeU32(uint32(size)))
	if err != nil {
		return 0, fmt.Errorf("allocate %d bytes: %w", size, err)
	}
	ptr := api.DecodeU32(res[0])
	if ptr == 0 {
		return 0, fmt.Errorf("allocate %d bytes: out of memory", size)
	}
	return ptr, nil
}

// free releases memory allocated by malloc.
func (in *instance) free(ptr uint32) error {
	if _, err := in.mod.ExportedFunction("free").Call(context.Background(), api.EncodeU32(ptr)); err != nil {
		return fmt.Errorf("free memory: %w", err)
	}
	return nil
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
