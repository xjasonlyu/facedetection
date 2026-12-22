//go:build unix

package allocator

import (
	"math"

	"github.com/tetratelabs/wazero/experimental"
	"golang.org/x/sys/unix"
)

// allocate reserves address space for a memory of up to max bytes. If that
// fails, it returns a memory on the Go heap.
func allocate(_, max uint64) experimental.LinearMemory {
	if max > math.MaxInt {
		return new(heapMemory)
	}
	buf, err := unix.Mmap(-1, 0, int(max), unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		return new(heapMemory)
	}
	return &mmapMemory{buf: buf[:0]}
}

var _ experimental.LinearMemory = (*mmapMemory)(nil)

// mmapMemory is a memory outside the Go heap. It grows in place, so its content
// is never copied, and the system only provides the pages that are used.
type mmapMemory struct {
	// buf has the accessible part as its length, and the reserved address
	// space as its capacity.
	buf []byte
}

// Reallocate grows the memory to size bytes, which must be a multiple of the
// Wasm page size, and so of the system page size.
func (m *mmapMemory) Reallocate(size uint64) []byte {
	if size > uint64(cap(m.buf)) {
		return nil
	}
	if n := uint64(len(m.buf)); size > n {
		if err := unix.Mprotect(m.buf[n:size], unix.PROT_READ|unix.PROT_WRITE); err != nil {
			return nil
		}
		m.buf = m.buf[:size]
	}
	return m.buf[:size:size]
}

func (m *mmapMemory) Free() {
	if m.buf != nil {
		_ = unix.Munmap(m.buf[:cap(m.buf)])
		m.buf = nil
	}
}
