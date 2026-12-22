package allocator

import (
	"testing"

	"github.com/tetratelabs/wazero/experimental"
)

const page = 1 << 16 // size of a Wasm page

// newReservedMemory returns a memory of up to max bytes, and skips the test if
// the platform cannot reserve address space.
func newReservedMemory(t *testing.T, max int) *reservedMemory {
	t.Helper()
	buf, err := reserve(max)
	if err != nil {
		t.Skip("cannot reserve address space:", err)
	}
	m := &reservedMemory{buf: buf[:0]}
	t.Cleanup(m.Free)
	return m
}

// testGrow checks that mem keeps its content and is zeroed as it grows.
func testGrow(t *testing.T, mem experimental.LinearMemory) {
	t.Helper()
	buf := mem.Reallocate(page)
	if len(buf) != page {
		t.Fatalf("got %d bytes, want %d", len(buf), page)
	}
	buf[0], buf[page-1] = 1, 2

	buf = mem.Reallocate(3 * page)
	if len(buf) != 3*page {
		t.Fatalf("got %d bytes, want %d", len(buf), 3*page)
	}
	if buf[0] != 1 || buf[page-1] != 2 {
		t.Error("the content changed")
	}
	for i, b := range buf[page:] {
		if b != 0 {
			t.Fatalf("new byte %d is %d, want 0", i, b)
		}
	}
	buf[3*page-1] = 3
}

func TestReservedMemory(t *testing.T) {
	mem := newReservedMemory(t, 4*page)
	testGrow(t, mem)

	before, after := mem.Reallocate(3*page), mem.Reallocate(4*page)
	if &before[0] != &after[0] {
		t.Error("the memory moved")
	}
	if buf := mem.Reallocate(5 * page); buf != nil {
		t.Errorf("got %d bytes over the limit, want nil", len(buf))
	}
	mem.Free()
	mem.Free() // must be safe to call again
}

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

func TestHeapMemory(t *testing.T) {
	mem := new(heapMemory)
	defer mem.Free()
	testGrow(t, mem)
}
