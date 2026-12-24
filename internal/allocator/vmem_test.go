//go:build unix || windows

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
	for _, size := range []uint64{0, pageSize} {
		mem := allocate(size, 4*pageSize)
		vm, ok := mem.(*virtualMemory)
		if !ok {
			t.Fatalf("allocate(%d, %d): got %T, want *virtualMemory", size, 4*pageSize, mem)
		}
		if uint64(len(vm.buf)) != size {
			t.Errorf("allocate(%d, %d): len(buf) = %d, want %d", size, 4*pageSize, len(vm.buf), size)
		}
		if size > 0 {
			b := vm.Reallocate(size)
			b[0], b[size-1] = 1, 2
		}
		mem.Free()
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
		t.Error("got non-nil slice after Free")
	}
	if b := mem.Reallocate(pageSize); b != nil {
		t.Errorf("got %d bytes after Free, want nil", len(b))
	}
}

func TestReserveCommitRelease(t *testing.T) {
	b, err := reserve(2 * pageSize)
	if err != nil {
		t.Fatal(err)
	}
	if err := commit(b[:pageSize]); err != nil {
		_ = release(b)
		t.Fatal(err)
	}
	b[0] = 1
	if err := release(b); err != nil {
		t.Fatalf("release: %v", err)
	}
}
