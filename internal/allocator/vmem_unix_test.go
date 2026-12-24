//go:build unix

package allocator

import "testing"

func TestVirtualMemoryCommitError(t *testing.T) {
	base := newVirtualMemory(t, 3*page)
	first := base.Reallocate(page)
	first[0] = 42

	// Only page-aligned addresses can be made accessible with mprotect,
	// so starting the new region at page-1 forces commit to fail.
	mem := virtualMemory{buf: base.buf[:page-1]}
	if buf := mem.Reallocate(2 * page); buf != nil {
		t.Errorf("got %d bytes, want nil", len(buf))
	}
	if len(mem.buf) != page-1 {
		t.Errorf("len(buf) = %d, want %d", len(mem.buf), page-1)
	}
	// The memory must stay usable at its old size and keep its content.
	if buf := mem.Reallocate(page - 1); len(buf) != page-1 || buf[0] != 42 {
		t.Errorf("got len=%d buf[0]=%d, want len=%d buf[0]=42", len(buf), buf[0], page-1)
	}
}

func TestUnixPrimitives(t *testing.T) {
	buf, err := reserve(page)
	if err != nil {
		t.Fatal(err)
	}
	if err := commit(buf); err != nil {
		_ = release(buf)
		t.Fatal(err)
	}
	buf[0] = 1
	if err := release(buf); err != nil {
		t.Fatalf("release failed: %v", err)
	}
}
