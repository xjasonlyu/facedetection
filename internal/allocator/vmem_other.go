//go:build !unix && !windows

package allocator

import (
	"errors"

	"github.com/tetratelabs/wazero/experimental"
)

// newVirtualMemory always fails, because reserving address space is not
// supported on this platform.
func newVirtualMemory(_, _ uint64) (experimental.LinearMemory, error) {
	return nil, errors.ErrUnsupported
}
