//go:build unix || windows

package allocator

import (
	"math"

	"github.com/tetratelabs/wazero/experimental"
)

// allocate reserves address space for a memory of up to limit bytes and commits
// the initial size bytes. If either fails, it releases any reservation and
// returns a memory on the Go heap.
func allocate(size, limit uint64) experimental.LinearMemory {
	if limit == 0 || limit > math.MaxInt {
		return new(heapMemory)
	}
	b, err := reserve(int(limit))
	if err != nil {
		return new(heapMemory)
	}
	m := &virtualMemory{buf: b[:0]}
	if m.Reallocate(size) == nil {
		m.Free()
		return new(heapMemory)
	}
	return m
}
