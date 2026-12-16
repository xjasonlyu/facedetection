// Package allocator provides memory for Wasm modules that grows in place.
package allocator

import (
	"context"
	"strconv"

	"github.com/tetratelabs/wazero/experimental"
)

// New returns an allocator that reserves address space for the maximum size of
// each memory, so that the memory never moves as it grows. If that fails, the
// memory is on the Go heap. It is meant for 64-bit platforms.
func New() experimental.MemoryAllocator {
	return experimental.MemoryAllocatorFunc(allocate)
}

// WithContext returns a context that makes the modules instantiated with it use
// the allocator that [New] returns. On 32-bit platforms, which do not have
// enough address space, it returns ctx.
func WithContext(ctx context.Context) context.Context {
	if strconv.IntSize < 64 {
		return ctx
	}
	return experimental.WithMemoryAllocator(ctx, New())
}
