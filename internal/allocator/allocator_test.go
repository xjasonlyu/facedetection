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

func TestNewContext(t *testing.T) {
	ctx := t.Context()
	if NewContext(ctx) == ctx {
		t.Fatal("NewContext returned the same context")
	}
}

func TestAllocateFallback(t *testing.T) {
	// Zero and huge limits cannot be reserved, and initSize > maxSize fails the
	// initial commit, so all of these must fall back to the Go heap.
	for _, tc := range []struct{ initSize, maxSize uint64 }{
		{0, 0},
		{0, 1 << 62},
		{0, 1 << 63},
		{2 * pageSize, pageSize},
	} {
		mem := allocate(tc.initSize, tc.maxSize)
		if _, ok := mem.(*heapMemory); !ok {
			t.Errorf("allocate(%d, %d): got %T, want *heapMemory", tc.initSize, tc.maxSize, mem)
		}
		mem.Free()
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
