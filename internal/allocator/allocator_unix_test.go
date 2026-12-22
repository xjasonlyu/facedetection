//go:build unix

package allocator

import "testing"

func TestReservedMemoryCommitError(t *testing.T) {
	// Only whole pages can be made accessible, so an unaligned address fails.
	mem := reservedMemory{buf: newReservedMemory(t, 2*page).buf[1:1]}
	if buf := mem.Reallocate(page); buf != nil {
		t.Errorf("got %d bytes, want nil", len(buf))
	}
	if len(mem.buf) != 0 {
		t.Errorf("the memory grew to %d bytes", len(mem.buf))
	}
}
