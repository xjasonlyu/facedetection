//go:build !unix && !windows

package allocator

import "github.com/tetratelabs/wazero/experimental"

// allocate returns a memory on the Go heap on platforms that do not reserve
// address space.
func allocate(_, _ uint64) experimental.LinearMemory {
	return new(heapMemory)
}
