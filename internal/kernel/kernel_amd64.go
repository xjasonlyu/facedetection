package kernel

import "golang.org/x/sys/cpu"

// pointwiseKernels holds the kernels by number of output channels.
var pointwiseKernels = func() map[int]pointwiseKernel {
	if !cpu.X86.HasAVX2 || !cpu.X86.HasFMA {
		return nil
	}
	return map[int]pointwiseKernel{
		16: {4, pointwise4x16},
		32: {2, pointwise2x32},
		64: {1, pointwise1x64},
	}
}()

// These compute blocks of 4, 2, or 1 pixels with 16, 32, or 64 output channels.
// Each block keeps 8 sums in registers, enough to hide the latency of FMA.
// inStep is in bytes, and blocks and channels must be positive.

//go:noescape
func pointwise4x16(out, in, weights, biases *byte, blocks, inStep, channels int, floor float32)

//go:noescape
func pointwise2x32(out, in, weights, biases *byte, blocks, inStep, channels int, floor float32)

//go:noescape
func pointwise1x64(out, in, weights, biases *byte, blocks, inStep, channels int, floor float32)
