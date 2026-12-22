//go:build !unix

package allocator

import "errors"

// reserve always fails, so commit and release are never called.
func reserve(int) ([]byte, error) { return nil, errors.ErrUnsupported }

func commit([]byte) error { return errors.ErrUnsupported }

func release([]byte) error { return errors.ErrUnsupported }
