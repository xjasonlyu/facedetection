package allocator

import "testing"

func TestAllocate(t *testing.T) {
	if vmem == nil {
		t.Skip("not supported on this platform")
	}
	mem := allocate(0, page)
	defer mem.Free()
	if _, ok := mem.(*reservedMemory); !ok {
		t.Errorf("got %T, want *reservedMemory", mem)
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
