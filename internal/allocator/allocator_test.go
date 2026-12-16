//go:build unix

package allocator

import (
	"testing"

	"github.com/tetratelabs/wazero/experimental"
)

func TestAllocate(t *testing.T) {
	const page = 1 << 16 // size of a Wasm page

	reserved := allocate(0, 4*page)
	if _, ok := reserved.(*heapMemory); ok {
		t.Fatal("cannot reserve address space")
	}
	// There is never enough address space for this one.
	heap := allocate(0, 1<<62)
	if _, ok := heap.(*heapMemory); !ok {
		t.Fatal("got no fallback")
	}

	for name, mem := range map[string]experimental.LinearMemory{"reserved": reserved, "heap": heap} {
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

func TestAllocateLimit(t *testing.T) {
	const page = 1 << 16
	mem := allocate(0, 2*page)
	defer mem.Free()
	if buf := mem.Reallocate(3 * page); buf != nil {
		t.Errorf("got %d bytes, want nil", len(buf))
	}
	if buf := mem.Reallocate(2 * page); len(buf) != 2*page {
		t.Errorf("got %d bytes, want %d", len(buf), 2*page)
	}
	mem.Free()
	mem.Free() // must be safe to call again
}
