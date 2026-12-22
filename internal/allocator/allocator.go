// Package allocator provides memory for Wasm modules that grows in place.
package allocator

import (
	"context"
	"math"

	"github.com/tetratelabs/wazero/experimental"
)

// WithContext returns a context that makes the modules instantiated with it use
// memory that never moves as it grows. Where address space for the maximum size
// cannot be reserved, such as on 32-bit platforms, the memory is on the Go heap.
func WithContext(ctx context.Context) context.Context {
	return experimental.WithMemoryAllocator(ctx, experimental.MemoryAllocatorFunc(allocate))
}

// allocate reserves address space for a memory of up to max bytes. If that
// fails, it returns a memory on the Go heap.
func allocate(_, max uint64) experimental.LinearMemory {
	if vmem == nil || max > math.MaxInt {
		return new(heapMemory)
	}
	buf, err := vmem.reserve(int(max))
	if err != nil {
		return new(heapMemory)
	}
	return &reservedMemory{vmem: vmem, buf: buf[:0]}
}
