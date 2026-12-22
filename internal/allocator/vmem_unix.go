//go:build unix

package allocator

import "golang.org/x/sys/unix"

var vmem virtualMemory = mmap{}

// mmap implements [virtualMemory] with the mmap family of system calls.
type mmap struct{}

func (mmap) reserve(size int) ([]byte, error) {
	return unix.Mmap(-1, 0, size, unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON)
}

func (mmap) commit(b []byte) error {
	return unix.Mprotect(b, unix.PROT_READ|unix.PROT_WRITE)
}

func (mmap) release(b []byte) error {
	return unix.Munmap(b)
}
