//go:build !wasm2go && (amd64 || arm64) && (darwin || freebsd || linux || netbsd || windows) && !ios

package facedetection

import (
	"context"
	_ "embed"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed lib/libfacedetection.wasm
var wasmBinary []byte

// loadWasm returns the runtime and the compiled module, which all modules
// share. They are created on first use and never closed.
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

// module is an instance of the Wasm module that runs on wazero.
type module struct {
	mod                            api.Module
	mallocFn, freeFn, facedetectFn api.Function
}

// newModule returns a new instance of the module. The runtime keeps a reference
// to the instance until it is closed.
func newModule() (*module, error) {
	r, m := loadWasm()
	// The module is a WASI reactor, so _initialize must run before any export.
	config := wazero.NewModuleConfig().
		WithName("").
		WithStartFunctions("_initialize")
	mod, err := r.InstantiateModule(context.Background(), m, config)
	if err != nil {
		return nil, err
	}
	return &module{
		mod:          mod,
		mallocFn:     mod.ExportedFunction("malloc"),
		freeFn:       mod.ExportedFunction("free"),
		facedetectFn: mod.ExportedFunction("facedetect_hw_cnn"),
	}, nil
}

func (m *module) malloc(size uint32) (uint32, error) {
	res, err := m.mallocFn.Call(context.Background(), uint64(size))
	if err != nil {
		return 0, err
	}
	return uint32(res[0]), nil
}

func (m *module) free(ptr uint32) error {
	_, err := m.freeFn.Call(context.Background(), uint64(ptr))
	return err
}

func (m *module) facedetect(result, pixels uint32, width, height, step int) error {
	_, err := m.facedetectFn.Call(context.Background(),
		uint64(result), uint64(pixels), uint64(width), uint64(height), uint64(step))
	return err
}

// read returns a view of size bytes of memory at ptr, or false if it is out of
// range.
func (m *module) read(ptr, size uint32) ([]byte, bool) {
	return m.mod.Memory().Read(ptr, size)
}

func (m *module) close() error {
	return m.mod.Close(context.Background())
}

func (m *module) closed() bool {
	return m.mod.IsClosed()
}
