// Package kernel implements the most expensive convolution of the model in
// assembly, using instructions that wazero cannot generate.
package kernel

import "math"

const floatSize = 4

// PointwiseSize describes the layout of the slices passed to [Pointwise].
type PointwiseSize struct {
	Pixels      int
	InStep      int // floats between the input pixels
	Channels    int // input channels to use, at most InStep
	OutChannels int // also the floats between the output pixels
}

// Pointwise computes a 1x1 convolution, followed by a ReLU if relu is set.
// The slices hold little-endian float32 values, and out must not overlap the
// others. The weights are ordered by input channel, then by output channel.
//
// It returns false without writing to out if there is no kernel for the CPU or
// the size, or if a slice is too short.
func Pointwise(out, in, weights, biases []byte, size PointwiseSize, relu bool) bool {
	k, ok := pointwiseKernels[size.OutChannels]
	if !ok || size.Pixels < k.pixels ||
		size.Channels < 1 || size.InStep < size.Channels ||
		!holds(in, size.Pixels, size.InStep) ||
		!holds(weights, size.Channels, size.OutChannels) ||
		!holds(biases, 1, size.OutChannels) ||
		!holds(out, size.Pixels, size.OutChannels) {
		return false
	}

	floor := float32(math.Inf(-1))
	if relu {
		floor = 0
	}
	run := func(first, blocks int) {
		k.run(&out[first*size.OutChannels*floatSize], &in[first*size.InStep*floatSize],
			&weights[0], &biases[0], blocks, size.InStep*floatSize, size.Channels, floor)
	}
	run(0, size.Pixels/k.pixels)
	if size.Pixels%k.pixels != 0 {
		// Compute some pixels again to fill the last block.
		run(size.Pixels-k.pixels, 1)
	}
	return true
}

// holds reports whether b has room for rows*cols floats.
func holds(b []byte, rows, cols int) bool {
	return rows > 0 && cols > 0 && cols <= len(b)/floatSize/rows
}

// pointwiseKernel computes blocks of a fixed number of pixels.
type pointwiseKernel struct {
	pixels int
	run    func(out, in, weights, biases *byte, blocks, inStep, channels int, floor float32)
}
