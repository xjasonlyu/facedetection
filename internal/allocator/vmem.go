package allocator

// virtualMemory manages address space with the system calls of a platform. Each
// platform sets vmem to its implementation, or to nil if it has none.
type virtualMemory interface {
	// reserve reserves size bytes of address space, which are not accessible.
	reserve(size int) ([]byte, error)

	// commit makes b, a part of a reservation, accessible.
	commit(b []byte) error

	// release releases b, a whole reservation.
	release(b []byte) error
}
