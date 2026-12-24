package allocator

import (
	"math"

	"github.com/tetratelabs/wazero/experimental"
)

var _ experimental.LinearMemory = (*heapMemory)(nil)

// heapMemory is a memory on the Go heap. It is used where address space cannot
// be reserved, and is copied as it grows, like the default memory of wazero.
type heapMemory struct {
	buf []byte
}

func (m *heapMemory) Reallocate(size uint64) []byte {
	if size > math.MaxInt {
		return nil
	}
	if n := uint64(len(m.buf)); size > n {
		m.buf = append(m.buf, make([]byte, size-n)...)
	}
	return m.buf[:size:size]
}

func (m *heapMemory) Free() {
	m.buf = nil
}
