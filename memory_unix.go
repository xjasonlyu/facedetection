//go:build unix

package facedetection

import "golang.org/x/sys/unix"

// reserve reserves size bytes of address space, which are not accessible.
func reserve(size int) ([]byte, error) {
	return unix.Mmap(-1, 0, size, unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON)
}

// commit makes b, a part of a reservation, accessible.
func commit(b []byte) error {
	return unix.Mprotect(b, unix.PROT_READ|unix.PROT_WRITE)
}

// release releases b, a whole reservation.
func release(b []byte) error {
	return unix.Munmap(b)
}
