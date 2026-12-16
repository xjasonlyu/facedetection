//go:build !unix && !windows

package facedetection

import "context"

// withAllocator returns ctx, which leaves the memory of modules to wazero.
func withAllocator(ctx context.Context) context.Context { return ctx }
