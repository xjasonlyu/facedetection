// Package allocator provides a wazero memory allocator that grows linear memory in place.
package allocator

import "github.com/tetratelabs/wazero/experimental"

// New returns an allocator whose memories grow in place without copying.
// Where address space for the maximum size cannot be reserved, such as on
// 32-bit platforms, the memory falls back to the Go heap.
func New() experimental.MemoryAllocator {
	return experimental.MemoryAllocatorFunc(allocate)
}

func allocate(size, limit uint64) experimental.LinearMemory {
	if m, err := newVirtualMemory(size, limit); err == nil {
		return m
	}
	return new(heapMemory)
}
