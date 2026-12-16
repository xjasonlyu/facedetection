//go:build !unix

package allocator

import "github.com/tetratelabs/wazero/experimental"

// allocate returns a memory on the Go heap.
func allocate(_, _ uint64) experimental.LinearMemory { return new(heapMemory) }
