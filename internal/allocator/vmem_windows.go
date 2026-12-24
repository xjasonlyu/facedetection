package allocator

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// reserve reserves size bytes of inaccessible virtual address space.
func reserve(size int) ([]byte, error) {
	addr, err := windows.VirtualAlloc(0, uintptr(size), windows.MEM_RESERVE, windows.PAGE_NOACCESS)
	if err != nil {
		return nil, err
	}
	// Converting addr directly is safe here, but go vet reports it.
	p := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	return unsafe.Slice((*byte)(p), size), nil
}

// commit makes b, a page-aligned subslice of a reservation, readable and writable.
func commit(b []byte) error {
	_, err := windows.VirtualAlloc(address(b), uintptr(len(b)), windows.MEM_COMMIT, windows.PAGE_READWRITE)
	return err
}

// release releases b, which must be the entire slice returned by reserve.
func release(b []byte) error {
	return windows.VirtualFree(address(b), 0, windows.MEM_RELEASE) // the size must be 0
}

func address(b []byte) uintptr {
	return uintptr(unsafe.Pointer(unsafe.SliceData(b)))
}
