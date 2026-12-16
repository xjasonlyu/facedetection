//go:build wasm2go || !(amd64 || arm64) || !(darwin || freebsd || linux || netbsd || windows) || ios

package facedetection

import "github.com/xjasonlyu/facedetection/internal/libfacedetection"

// module is an instance of the Wasm module translated to Go. A trap in it
// panics.
type module struct {
	mod *libfacedetection.Module // nil if closed
}

// newModule returns a new instance of the module.
func newModule() (*module, error) {
	mod := libfacedetection.New(wasi{})
	// The module is a WASI reactor, so _initialize must run before any export.
	mod.X_initialize()
	return &module{mod}, nil
}

func (m *module) malloc(size uint32) (uint32, error) {
	return uint32(m.mod.Xmalloc(int32(size))), nil
}

func (m *module) free(ptr uint32) error {
	m.mod.Xfree(int32(ptr))
	return nil
}

func (m *module) facedetect(result, pixels uint32, width, height, step int) error {
	m.mod.Xfacedetect_hw_cnn(int32(result), int32(pixels), int32(width), int32(height), int32(step))
	return nil
}

// read returns a view of size bytes of memory at ptr, or false if it is out of
// range.
func (m *module) read(ptr, size uint32) ([]byte, bool) {
	mem := *m.mod.Xmemory().Slice()
	start, end := uint64(ptr), uint64(ptr)+uint64(size)
	if end > uint64(len(mem)) {
		return nil, false
	}
	return mem[start:end:end], true
}

func (m *module) close() error {
	m.mod = nil
	return nil
}

func (m *module) closed() bool {
	return m.mod == nil
}

// wasi implements the WASI functions that the module imports. The module does
// no I/O, so they all fail.
type wasi struct{}

const errnoBadf = 8 // bad file descriptor

func (wasi) Xfd_close(_ int32) int32                     { return errnoBadf }
func (wasi) Xfd_seek(_ int32, _ int64, _, _ int32) int32 { return errnoBadf }
func (wasi) Xfd_write(_, _, _, _ int32) int32            { return errnoBadf }
