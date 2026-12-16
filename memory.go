//go:build unix || windows

package facedetection

import (
	"context"
	"strconv"

	"github.com/tetratelabs/wazero/experimental"
)

// withAllocator returns a context that makes the modules instantiated with it
// use [allocate]. On 32-bit platforms, which do not have enough address space,
// it returns ctx.
func withAllocator(ctx context.Context) context.Context {
	if strconv.IntSize < 64 {
		return ctx
	}
	return experimental.WithMemoryAllocator(ctx, experimental.MemoryAllocatorFunc(allocate))
}

// allocate reserves address space for a memory of up to max bytes. If that
// fails, it returns a memory on the Go heap.
func allocate(_, max uint64) experimental.LinearMemory {
	buf, err := reserve(int(max))
	if err != nil {
		return new(heapMemory)
	}
	return &reservedMemory{buf: buf}
}

// reservedMemory is a memory outside the Go heap. It grows in place, so its
// content is never copied, and the system only provides the pages that are used.
type reservedMemory struct {
	buf  []byte // the reserved address space
	size uint64 // size of the accessible part
}

// Reallocate grows the memory to size bytes, which must be a multiple of the
// Wasm page size, and so of the system page size.
func (m *reservedMemory) Reallocate(size uint64) []byte {
	if size > uint64(len(m.buf)) {
		return nil
	}
	if size > m.size {
		if err := commit(m.buf[m.size:size]); err != nil {
			return nil
		}
		m.size = size
	}
	return m.buf[:size:size]
}

func (m *reservedMemory) Free() {
	if m.buf != nil {
		_ = release(m.buf)
		*m = reservedMemory{}
	}
}

// heapMemory is a memory on the Go heap.
type heapMemory []byte

func (m *heapMemory) Reallocate(size uint64) []byte {
	if n := uint64(len(*m)); size > n {
		*m = append(*m, make([]byte, size-n)...)
	}
	return (*m)[:size]
}

func (m *heapMemory) Free() { *m = nil }
