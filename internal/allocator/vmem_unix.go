//go:build unix

package allocator

import "golang.org/x/sys/unix"

// reserve reserves size bytes of inaccessible virtual address space.
func reserve(size int) ([]byte, error) {
	return unix.Mmap(-1, 0, size, unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON)
}

// commit makes b, a page-aligned subslice of a reservation, readable and writable.
func commit(b []byte) error {
	return unix.Mprotect(b, unix.PROT_READ|unix.PROT_WRITE)
}

// release releases b, which must be the entire slice returned by reserve.
func release(b []byte) error {
	return unix.Munmap(b)
}
