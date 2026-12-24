package facedetection

import (
	"fmt"
	"image"
	"runtime"
	"testing"
)

// runSizes runs f as a sub-benchmark for each image size. The images show the
// same eight faces.
func runSizes(b *testing.B, f func(b *testing.B, img image.Image)) {
	src := readImage(b, "testdata/group.jpg")
	for _, size := range []image.Point{{320, 240}, {640, 480}, {1920, 1080}} {
		img := resize(src, size)
		b.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(b *testing.B) {
			b.ReportAllocs()
			f(b, img)
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "images/s")
		})
	}
}

// resize scales img to size with nearest-neighbor sampling.
func resize(img image.Image, size image.Point) image.Image {
	src := img.Bounds()
	dst := image.NewRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			dst.Set(x, y, img.At(src.Min.X+x*src.Dx()/size.X, src.Min.Y+y*src.Dy()/size.Y))
		}
	}
	return dst
}

// BenchmarkDetect measures the function [Detect], which creates a detector for
// every image.
func BenchmarkDetect(b *testing.B) {
	runSizes(b, func(b *testing.B, img image.Image) {
		for b.Loop() {
			if _, err := Detect(img); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkDetector measures a detector that is reused for every image.
func BenchmarkDetector(b *testing.B) {
	runSizes(b, func(b *testing.B, img image.Image) {
		d := newTestDetector(b)
		if _, err := d.Detect(img); err != nil { // grow the memory
			b.Fatal(err)
		}
		for b.Loop() {
			if _, err := d.Detect(img); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkDetectorParallel measures one reused detector per goroutine. The
// time is per image over all goroutines.
func BenchmarkDetectorParallel(b *testing.B) {
	runSizes(b, func(b *testing.B, img image.Image) {
		detectors := make(chan *detector, runtime.GOMAXPROCS(0))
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
			for pb.Next() {
				if _, err := d.Detect(img); err != nil {
					b.Error(err)
					return
				}
			}
		})
	})
}
