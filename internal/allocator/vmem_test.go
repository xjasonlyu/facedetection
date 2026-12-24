//go:build unix

package allocator

import "testing"

// newVirtualMemory returns a virtualMemory of up to size bytes and releases it
// when the test ends.
func newVirtualMemory(t *testing.T, size int) *virtualMemory {
	t.Helper()
	b, err := reserve(size)
	if err != nil {
		t.Fatal(err)
	}
	m := &virtualMemory{buf: b[:0]}
	t.Cleanup(m.Free)
	return m
}

func TestAllocate(t *testing.T) {
	mem := allocate(0, pageSize)
	defer mem.Free()
	if _, ok := mem.(*virtualMemory); !ok {
		t.Errorf("got %T, want *virtualMemory", mem)
	}
}

func TestVirtualMemory(t *testing.T) {
	mem := newVirtualMemory(t, 4*pageSize)
	if b := mem.Reallocate(0); len(b) != 0 || cap(b) != 0 {
		t.Fatalf("got len=%d cap=%d, want 0", len(b), cap(b))
	}
	testGrow(t, mem)

	before, after := mem.Reallocate(3*pageSize), mem.Reallocate(4*pageSize)
	if &before[0] != &after[0] {
		t.Error("the memory moved")
	}
	if cap(after) != 4*pageSize {
		t.Errorf("got cap=%d, want %d", cap(after), 4*pageSize)
	}
	if b := mem.Reallocate(5 * pageSize); b != nil {
		t.Errorf("got %d bytes over the limit, want nil", len(b))
	}

	mem.Free()
	mem.Free() // must be safe to call again
	if b := mem.Reallocate(0); b != nil {
		t.Errorf("got non-nil slice after Free")
	}
	if b := mem.Reallocate(pageSize); b != nil {
		t.Errorf("got %d bytes after Free, want nil", len(b))
	}
}
