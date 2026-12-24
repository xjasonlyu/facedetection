//go:build !unix && !windows

package allocator

import "github.com/tetratelabs/wazero/experimental"

// newVirtualMemory always returns nil, because reserving address space is not
// supported on this platform.
func newVirtualMemory(_, _ uint64) experimental.LinearMemory {
	return nil
}
