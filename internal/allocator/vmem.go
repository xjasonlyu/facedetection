//go:build unix

package allocator

import (
	"math"
	"strconv"

	"github.com/tetratelabs/wazero/experimental"
)

var _ experimental.LinearMemory = (*virtualMemory)(nil)

// allocate reserves address space for a memory of up to max bytes. If that
// fails, or on 32-bit platforms, it returns a memory on the Go heap.
func allocate(_, max uint64) experimental.LinearMemory {
	if strconv.IntSize < 64 || max == 0 || max > math.MaxInt {
		return new(heapMemory)
	}
	buf, err := reserve(int(max))
	if err != nil {
		return new(heapMemory)
	}
	return &virtualMemory{buf: buf[:0:len(buf)]}
}

// virtualMemory is a memory outside the Go heap. It grows in place, so its
// content is never copied, and the system only provides the pages that are used.
type virtualMemory struct {
	// buf has the accessible part as its length, and the reserved address
	// space as its capacity.
	buf []byte
}

// Reallocate grows the memory to size bytes, which must be a multiple of the
// Wasm page size, and so of the system page size.
func (m *virtualMemory) Reallocate(size uint64) []byte {
	if m.buf == nil || size > uint64(cap(m.buf)) {
		return nil
	}
	if n := uint64(len(m.buf)); size > n {
		if err := commit(m.buf[n:size]); err != nil {
			return nil
		}
		m.buf = m.buf[:size]
	}
	return m.buf[:size:size]
}

func (m *virtualMemory) Free() {
	if m.buf != nil {
		_ = release(m.buf[:cap(m.buf)])
		m.buf = nil
	}
}
