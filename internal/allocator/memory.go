package allocator

import "github.com/tetratelabs/wazero/experimental"

var (
	_ experimental.LinearMemory = (*reservedMemory)(nil)
	_ experimental.LinearMemory = (*heapMemory)(nil)
)

// reservedMemory is a memory outside the Go heap. It grows in place, so its
// content is never copied, and the system only provides the pages that are used.
type reservedMemory struct {
	vmem virtualMemory

	// buf has the accessible part as its length, and the reserved address
	// space as its capacity.
	buf []byte
}

// Reallocate grows the memory to size bytes, which must be a multiple of the
// Wasm page size, and so of the system page size.
func (m *reservedMemory) Reallocate(size uint64) []byte {
	if size > uint64(cap(m.buf)) {
		return nil
	}
	if n := uint64(len(m.buf)); size > n {
		if err := m.vmem.commit(m.buf[n:size]); err != nil {
			return nil
		}
		m.buf = m.buf[:size]
	}
	return m.buf[:size:size]
}

func (m *reservedMemory) Free() {
	if m.buf != nil {
		_ = m.vmem.release(m.buf[:cap(m.buf)])
		m.buf = nil
	}
}

// heapMemory is a memory on the Go heap. It is used where address space cannot
// be reserved, and is copied as it grows, like the default memory of wazero.
type heapMemory struct {
	buf []byte
}

func (m *heapMemory) Reallocate(size uint64) []byte {
	if n := uint64(len(m.buf)); size > n {
		m.buf = append(m.buf, make([]byte, size-n)...)
	}
	return m.buf[:size]
}

func (m *heapMemory) Free() { m.buf = nil }
