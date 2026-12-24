// Package allocator provides a wazero memory allocator that grows linear memory in place.
package allocator

import (
	"context"

	"github.com/tetratelabs/wazero/experimental"
)

// WithMemory returns a copy of ctx configured so modules instantiated with it
// grow their linear memory in place without copying. Where address space for
// the maximum size cannot be reserved, such as on 32-bit platforms, the memory
// falls back to the Go heap.
func WithMemory(ctx context.Context) context.Context {
	return experimental.WithMemoryAllocator(ctx, experimental.MemoryAllocatorFunc(allocate))
}
