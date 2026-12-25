package kernel

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
)

func encode(fs []float32) []byte {
	b, err := binary.Append(nil, binary.LittleEndian, fs)
	if err != nil {
		panic(err)
	}
	return b
}

func randFloats(r *rand.Rand, n int) []float32 {
	fs := make([]float32, n)
	for i := range fs {
		fs[i] = r.Float32()*2 - 1
	}
	return fs
}

func skipWithoutKernels(t testing.TB) {
	t.Helper()
	if len(pointwiseKernels) == 0 {
		t.Skip("no kernels for this CPU")
	}
}

func TestPointwise(t *testing.T) {
	skipWithoutKernels(t)
	r := rand.New(rand.NewPCG(1, 2))
	for _, outChannels := range []int{16, 32, 64} {
		for _, channels := range []int{1, 3, 28, 64} {
			for _, pixels := range []int{4, 5, 6, 7, 8, 21} {
				for _, relu := range []bool{false, true} {
					size := PointwiseSize{pixels, channels + 4, channels, outChannels}
					t.Run(fmt.Sprintf("%+v/relu=%v", size, relu), func(t *testing.T) {
						testPointwise(t, r, size, relu)
					})
				}
			}
		}
	}
}

func testPointwise(t *testing.T, r *rand.Rand, size PointwiseSize, relu bool) {
	in := randFloats(r, size.Pixels*size.InStep)
	weights := randFloats(r, size.Channels*size.OutChannels)
	biases := randFloats(r, size.OutChannels)

	// The bytes around the output must not change.
	const guard = 64
	n := size.Pixels * size.OutChannels * floatSize
	buf := bytes.Repeat([]byte{0xa5}, guard+n+guard)
	if !Pointwise(buf[guard:][:n], encode(in), encode(weights), encode(biases), size, relu) {
		t.Fatal("Pointwise returned false")
	}
	want := bytes.Repeat([]byte{0xa5}, guard)
	if !bytes.Equal(buf[:guard], want) || !bytes.Equal(buf[guard+n:], want) {
		t.Fatal("wrote outside the output")
	}

	for i := range size.Pixels * size.OutChannels {
		p, oc := i/size.OutChannels, i%size.OutChannels
		sum := float64(biases[oc])
		for ic := range size.Channels {
			sum += float64(in[p*size.InStep+ic]) * float64(weights[ic*size.OutChannels+oc])
		}
		if relu {
			sum = max(sum, 0)
		}
		got := math.Float32frombits(binary.LittleEndian.Uint32(buf[guard+i*floatSize:]))
		if math.Abs(float64(got)-sum) > 1e-5 {
			t.Fatalf("pixel %d, channel %d: got %v, want %v", p, oc, got, sum)
		}
	}
}

func TestPointwiseUnsupported(t *testing.T) {
	size := PointwiseSize{Pixels: 4, InStep: 8, Channels: 8, OutChannels: 16}
	const in, weights, biases, out = 4 * 8 * 4, 8 * 16 * 4, 16 * 4, 4 * 16 * 4
	for _, tt := range []struct {
		name                     string
		out, in, weights, biases int
		change                   func(*PointwiseSize)
	}{
		{"short out", out - 1, in, weights, biases, nil},
		{"short in", out, in - 1, weights, biases, nil},
		{"short weights", out, in, weights - 1, biases, nil},
		{"short biases", out, in, weights, biases - 1, nil},
		{"no channels", out, in, weights, biases, func(s *PointwiseSize) { s.Channels = 0 }},
		{"negative pixels", out, in, weights, biases, func(s *PointwiseSize) { s.Pixels = -4 }},
		{"too few pixels", out, in, weights, biases, func(s *PointwiseSize) { s.Pixels = 3 }},
		{"small step", out, in, weights, biases, func(s *PointwiseSize) { s.InStep = 7 }},
		{"huge step", out, in, weights, biases, func(s *PointwiseSize) { s.InStep = math.MaxInt }},
		{"other channels", out, in, weights, biases, func(s *PointwiseSize) { s.OutChannels = 8 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := size
			if tt.change != nil {
				tt.change(&s)
			}
			if Pointwise(make([]byte, tt.out), make([]byte, tt.in),
				make([]byte, tt.weights), make([]byte, tt.biases), s, false) {
				t.Error("Pointwise returned true")
			}
		})
	}
}
