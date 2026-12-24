// Package allocator provides memory for Wasm modules that grows in place.
package allocator

import (
	"context"

	"github.com/tetratelabs/wazero/experimental"
)

// NewContext returns a context that makes the modules instantiated with it use
// memory that never moves as it grows. Where address space for the maximum size
// cannot be reserved, such as on 32-bit platforms, the memory is on the Go heap.
func NewContext(ctx context.Context) context.Context {
	return experimental.WithMemoryAllocator(ctx, experimental.MemoryAllocatorFunc(allocate))
}
