package allocator

import (
	"errors"
	"testing"

	"github.com/tetratelabs/wazero/experimental"
)

const page = 1 << 16 // size of a Wasm page

// newReservedMemory returns a memory of up to max bytes, and skips the test if
// the platform does not support it.
func newReservedMemory(t *testing.T, max int) *reservedMemory {
	t.Helper()
	if vmem == nil {
		t.Skip("not supported on this platform")
	}
	buf, err := vmem.reserve(max)
	if err != nil {
		t.Fatal(err)
	}
	m := &reservedMemory{vmem: vmem, buf: buf[:0]}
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

// failingCommit is a [virtualMemory] that cannot make memory accessible.
type failingCommit struct{ virtualMemory }

func (failingCommit) commit([]byte) error { return errors.New("out of memory") }

func TestReservedMemoryCommitError(t *testing.T) {
	mem := newReservedMemory(t, 2*page)
	mem.Reallocate(page)

	mem.vmem = failingCommit{mem.vmem}
	if buf := mem.Reallocate(2 * page); buf != nil {
		t.Errorf("got %d bytes, want nil", len(buf))
	}
	// The memory must stay usable at its old size.
	if buf := mem.Reallocate(page); len(buf) != page {
		t.Errorf("got %d bytes, want %d", len(buf), page)
	}
}

func TestHeapMemory(t *testing.T) {
	mem := new(heapMemory)
	defer mem.Free()
	testGrow(t, mem)
}
