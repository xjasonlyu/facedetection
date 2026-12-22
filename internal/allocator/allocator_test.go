package allocator

import (
	"testing"

	"github.com/tetratelabs/wazero/experimental"
)

const page = 1 << 16 // size of a Wasm page

// TestGrow checks that memories keep their content and are zeroed as they grow.
func TestGrow(t *testing.T) {
	for name, mem := range map[string]experimental.LinearMemory{
		"platform": allocate(0, 4*page),
		"heap":     new(heapMemory),
	} {
		t.Run(name, func(t *testing.T) {
			defer mem.Free()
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
		})
	}
}

func TestAllocateFallback(t *testing.T) {
	// There is never enough address space for these.
	for _, max := range []uint64{1 << 62, 1 << 63} {
		mem := allocate(0, max)
		defer mem.Free()
		if _, ok := mem.(*heapMemory); !ok {
			t.Errorf("max %d: got %T, want *heapMemory", max, mem)
		}
	}
}
