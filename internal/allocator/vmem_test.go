//go:build unix

package allocator

import (
	"strconv"
	"testing"
)

// newVirtualMemory returns a virtualMemory of up to max bytes and releases it
// when the test ends.
func newVirtualMemory(t *testing.T, max int) *virtualMemory {
	t.Helper()
	buf, err := reserve(max)
	if err != nil {
		t.Fatal(err)
	}
	m := &virtualMemory{buf: buf[:0:len(buf)]}
	t.Cleanup(m.Free)
	return m
}

func TestAllocate(t *testing.T) {
	mem := allocate(0, page)
	defer mem.Free()
	if strconv.IntSize < 64 {
		if _, ok := mem.(*heapMemory); !ok {
			t.Errorf("got %T, want *heapMemory", mem)
		}
		return
	}
	if _, ok := mem.(*virtualMemory); !ok {
		t.Errorf("got %T, want *virtualMemory", mem)
	}
}

func TestVirtualMemory(t *testing.T) {
	mem := newVirtualMemory(t, 4*page)
	if buf := mem.Reallocate(0); len(buf) != 0 || cap(buf) != 0 {
		t.Fatalf("got len=%d cap=%d, want 0", len(buf), cap(buf))
	}
	testGrow(t, mem)

	before, after := mem.Reallocate(3*page), mem.Reallocate(4*page)
	if &before[0] != &after[0] {
		t.Error("the memory moved")
	}
	if cap(after) != 4*page {
		t.Errorf("got cap=%d, want %d", cap(after), 4*page)
	}
	if buf := mem.Reallocate(5 * page); buf != nil {
		t.Errorf("got %d bytes over the limit, want nil", len(buf))
	}

	mem.Free()
	mem.Free() // must be safe to call again
	if buf := mem.Reallocate(page); buf != nil {
		t.Errorf("got %d bytes after Free, want nil", len(buf))
	}
}
