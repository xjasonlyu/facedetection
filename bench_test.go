package facedetection

import (
	"fmt"
	"image"
	"runtime"
	"testing"
)

// benchmarkImages runs f as a sub-benchmark for each test image, named after its size.
func benchmarkImages(b *testing.B, f func(b *testing.B, img image.Image)) {
	for _, name := range []string{
		"astronaut.jpg",
		"astronaut_class_2013.jpg",
		"astronaut_class_1998.jpg",
	} {
		img := readImage(b, "testdata/"+name)
		size := img.Bounds().Size()
		b.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(b *testing.B) {
			b.ReportAllocs()
			f(b, img)
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "images/s")
		})
	}
}

// Unlike BenchmarkDetector, this creates a detector for every image.
func BenchmarkDetect(b *testing.B) {
	benchmarkImages(b, func(b *testing.B, img image.Image) {
		for b.Loop() {
			if _, err := Detect(img); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// The Wasm memory is not on the Go heap, so B/op does not include it.
func BenchmarkDetector(b *testing.B) {
	benchmarkImages(b, func(b *testing.B, img image.Image) {
		d := newTestDetector(b)
		if _, err := d.Detect(img); err != nil { // grow the memory
			b.Fatal(err)
		}
		for b.Loop() {
			if _, err := d.Detect(img); err != nil {
				b.Fatal(err)
			}
		}
		b.ReportMetric(float64(d.mod.Memory().Size())/(1<<20), "wasm-MiB")
	})
}

func BenchmarkDetectorParallel(b *testing.B) {
	benchmarkImages(b, func(b *testing.B, img image.Image) {
		detectors := make(chan *Detector, runtime.GOMAXPROCS(0))
		for range cap(detectors) {
			d := newTestDetector(b)
			if _, err := d.Detect(img); err != nil { // grow the memory
				b.Fatal(err)
			}
			detectors <- d
		}
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			d := <-detectors
			defer func() { detectors <- d }()
			for pb.Next() {
				if _, err := d.Detect(img); err != nil {
					b.Error(err)
					return
				}
			}
		})
	})
}
