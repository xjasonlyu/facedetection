//go:build unix || windows

package allocator

import (
	"errors"
	"math"

	"github.com/tetratelabs/wazero/experimental"
)

var _ experimental.LinearMemory = (*virtualMemory)(nil)

// virtualMemory is a memory outside the Go heap. It grows in place, so its
// content is never copied, and the system only provides the pages that are used.
type virtualMemory struct {
	// buf has the accessible part as its length, and the reserved address
	// space as its capacity.
	buf []byte
}

// newVirtualMemory reserves address space for a memory of up to limit bytes and
// commits the initial size bytes. If either fails, it releases any reservation
// and returns an error.
func newVirtualMemory(size, limit uint64) (experimental.LinearMemory, error) {
	if limit > math.MaxInt {
		return nil, errors.New("limit is too large")
	}
	b, err := reserve(int(limit))
	if err != nil {
		return nil, err
	}
	m := &virtualMemory{buf: b[:0]}
	if m.Reallocate(size) == nil {
		m.Free()
		return nil, errors.New("cannot commit the initial size")
	}
	return m, nil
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
		release(m.buf[:cap(m.buf)])
		m.buf = nil
	}
}
