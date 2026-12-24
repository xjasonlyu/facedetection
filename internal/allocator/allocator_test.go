package allocator

import (
	"testing"

	"github.com/tetratelabs/wazero/experimental"
)

const pageSize = 1 << 16 // size of a Wasm page

// testGrow checks that mem keeps its content, zeroes new pages, and caps the
// returned slice to the requested size.
func testGrow(t *testing.T, mem experimental.LinearMemory) {
	t.Helper()
	b := mem.Reallocate(pageSize)
	if len(b) != pageSize || cap(b) != pageSize {
		t.Fatalf("got len=%d cap=%d, want %d", len(b), cap(b), pageSize)
	}
	b[0], b[pageSize-1] = 1, 2

	b = mem.Reallocate(3 * pageSize)
	if len(b) != 3*pageSize || cap(b) != 3*pageSize {
		t.Fatalf("got len=%d cap=%d, want %d", len(b), cap(b), 3*pageSize)
	}
	if b[0] != 1 || b[pageSize-1] != 2 {
		t.Error("the content changed")
	}
	for i, v := range b[pageSize:] {
		if v != 0 {
			t.Fatalf("new byte %d is %d, want 0", i, v)
		}
	}
	b[3*pageSize-1] = 3
}

func TestWithContext(t *testing.T) {
	ctx := t.Context()
	if WithContext(ctx) == ctx {
		t.Fatal("WithContext returned the same context")
	}
}

func TestAllocateFallback(t *testing.T) {
	// Zero cannot be reserved, and there is never enough address space for the rest.
	for _, size := range []uint64{0, 1 << 62, 1 << 63} {
		mem := allocate(0, size)
		defer mem.Free()
		if _, ok := mem.(*heapMemory); !ok {
			t.Errorf("size %d: got %T, want *heapMemory", size, mem)
		}
	}
}

func TestHeapMemory(t *testing.T) {
	mem := new(heapMemory)
	defer mem.Free()
	testGrow(t, mem)

	if b := mem.Reallocate(pageSize); len(b) != pageSize || cap(b) != pageSize {
		t.Errorf("got len=%d cap=%d, want %d", len(b), cap(b), pageSize)
	}
}
