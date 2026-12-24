package allocator

import (
	"context"
	"testing"

	"github.com/tetratelabs/wazero/experimental"
)

const page = 1 << 16 // size of a Wasm page

// testGrow checks that mem keeps its content, zeroes new pages, and caps the
// returned slice to the requested size.
func testGrow(t *testing.T, mem experimental.LinearMemory) {
	t.Helper()
	buf := mem.Reallocate(page)
	if len(buf) != page || cap(buf) != page {
		t.Fatalf("got len=%d cap=%d, want %d", len(buf), cap(buf), page)
	}
	buf[0], buf[page-1] = 1, 2

	buf = mem.Reallocate(3 * page)
	if len(buf) != 3*page || cap(buf) != 3*page {
		t.Fatalf("got len=%d cap=%d, want %d", len(buf), cap(buf), 3*page)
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

func TestWithContext(t *testing.T) {
	if WithContext(context.Background()) == nil {
		t.Fatal("got nil context")
	}
}

func TestAllocateFallback(t *testing.T) {
	// Zero cannot be reserved, and there is never enough address space for the rest.
	for _, max := range []uint64{0, 1 << 62, 1 << 63} {
		mem := allocate(0, max)
		defer mem.Free()
		if _, ok := mem.(*heapMemory); !ok {
			t.Errorf("max %d: got %T, want *heapMemory", max, mem)
		}
	}
}

func TestHeapMemory(t *testing.T) {
	mem := new(heapMemory)
	defer mem.Free()
	testGrow(t, mem)

	if buf := mem.Reallocate(page); len(buf) != page || cap(buf) != page {
		t.Errorf("got len=%d cap=%d, want %d", len(buf), cap(buf), page)
	}
	if buf := mem.Reallocate(1 << 63); buf != nil {
		t.Errorf("got %d bytes for overflowing size, want nil", len(buf))
	}
}
