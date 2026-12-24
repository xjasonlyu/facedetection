//go:build unix

package allocator

import "testing"

func TestVirtualMemoryCommitError(t *testing.T) {
	base := newVirtualMemory(t, 3*pageSize)
	b := base.Reallocate(pageSize)
	b[0] = 42

	// Only page-aligned addresses can be made accessible with mprotect,
	// so starting the new region at pageSize-1 forces commit to fail.
	mem := virtualMemory{buf: base.buf[:pageSize-1]}
	if got := mem.Reallocate(2 * pageSize); got != nil {
		t.Errorf("got %d bytes, want nil", len(got))
	}
	if len(mem.buf) != pageSize-1 {
		t.Errorf("len(buf) = %d, want %d", len(mem.buf), pageSize-1)
	}
	// The memory must stay usable at its old size and keep its content.
	if got := mem.Reallocate(pageSize - 1); len(got) != pageSize-1 || got[0] != 42 {
		t.Errorf("got len=%d got[0]=%d, want len=%d got[0]=42", len(got), got[0], pageSize-1)
	}
}

func TestReserveCommitRelease(t *testing.T) {
	b, err := reserve(pageSize)
	if err != nil {
		t.Fatal(err)
	}
	if err := commit(b); err != nil {
		_ = release(b)
		t.Fatal(err)
	}
	b[0] = 1
	if err := release(b); err != nil {
		t.Fatalf("release failed: %v", err)
	}
}
