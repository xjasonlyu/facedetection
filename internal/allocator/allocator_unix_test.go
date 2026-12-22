//go:build unix

package allocator

import "testing"

// newMmapMemory returns a memory of up to max bytes.
func newMmapMemory(t *testing.T, max uint64) *mmapMemory {
	t.Helper()
	mem, ok := allocate(0, max).(*mmapMemory)
	if !ok {
		t.Fatal("cannot reserve address space")
	}
	t.Cleanup(mem.Free)
	return mem
}

func TestMmapMemory(t *testing.T) {
	mem := newMmapMemory(t, 2*page)
	before, after := mem.Reallocate(page), mem.Reallocate(2*page)
	if &before[0] != &after[0] {
		t.Error("the memory moved")
	}
	if buf := mem.Reallocate(3 * page); buf != nil {
		t.Errorf("got %d bytes over the limit, want nil", len(buf))
	}
	mem.Free()
	mem.Free() // must be safe to call again
}

func TestMmapMemoryGrowError(t *testing.T) {
	// Only whole pages can be made accessible, so an unaligned address fails.
	mem := mmapMemory{buf: newMmapMemory(t, 2*page).buf[1:1]}
	if buf := mem.Reallocate(page); buf != nil {
		t.Errorf("got %d bytes, want nil", len(buf))
	}
	if len(mem.buf) != 0 {
		t.Errorf("the memory grew to %d bytes", len(mem.buf))
	}
}
