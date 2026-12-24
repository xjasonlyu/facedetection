//go:build unix

package allocator

import (
	"math"

	"github.com/tetratelabs/wazero/experimental"
)

var _ experimental.LinearMemory = (*virtualMemory)(nil)

// allocate reserves address space for a memory of up to maxSize bytes and
// commits the initial initSize bytes. If either fails, it releases any
// reservation and returns a memory on the Go heap.
func allocate(initSize, maxSize uint64) experimental.LinearMemory {
	if maxSize > math.MaxInt {
		return new(heapMemory)
	}
	b, err := reserve(int(maxSize))
	if err != nil {
		return new(heapMemory)
	}
	m := &virtualMemory{buf: b[:0]}
	if m.Reallocate(initSize) == nil {
		m.Free()
		return new(heapMemory)
	}
	return m
}

// virtualMemory is a memory outside the Go heap. It grows in place, so its
// content is never copied, and the system only provides the pages that are used.
type virtualMemory struct {
	// buf has the accessible part as its length, and the reserved address
	// space as its capacity.
	buf []byte
}

// Reallocate grows the memory to size bytes, returning nil if size exceeds the
// reservation or committing new pages fails. size must be a multiple of the
// Wasm page size (and therefore of the system page size).
func (m *virtualMemory) Reallocate(size uint64) []byte {
	if size > uint64(cap(m.buf)) {
		return nil
	}
	if n := uint64(len(m.buf)); size > n {
		if err := commit(m.buf[n:size]); err != nil {
			return nil
		}
		m.buf = m.buf[:size]
	}
	// Cap the returned slice so callers cannot access uncommitted pages.
	return m.buf[:size:size]
}

// Free releases the reserved address space.
func (m *virtualMemory) Free() {
	if m.buf != nil {
		// Pass the full reservation, not just the committed prefix.
		_ = release(m.buf[:cap(m.buf)])
		m.buf = nil
	}
}
