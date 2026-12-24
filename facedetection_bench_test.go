package facedetection

import (
	"fmt"
	"image"
	"runtime"
	"testing"
)

const (
	smallImage = "testdata/single.jpg"
	largeImage = "testdata/group.jpg"
)

// runImages runs f as a sub-benchmark for each named image. The sub-benchmarks
// are named after the size of the image.
func runImages(b *testing.B, names []string, f func(b *testing.B, img image.Image)) {
	for _, name := range names {
		img := readImage(b, name)
		size := img.Bounds().Size()
		b.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(b *testing.B) {
			b.ReportAllocs()
			f(b, img)
			b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "images/s")
		})
	}
}

// BenchmarkDetect measures the function [Detect], which creates a detector for
// every image.
func BenchmarkDetect(b *testing.B) {
	runImages(b, []string{smallImage, largeImage}, func(b *testing.B, img image.Image) {
		for b.Loop() {
			if _, err := Detect(img); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkDetector measures a detector that is reused for every image.
func BenchmarkDetector(b *testing.B) {
	runImages(b, []string{smallImage, largeImage}, func(b *testing.B, img image.Image) {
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
// time is per image over all goroutines. It leaves out the large image, which
// takes several hundred megabytes per detector.
func BenchmarkDetectorParallel(b *testing.B) {
	runImages(b, []string{smallImage}, func(b *testing.B, img image.Image) {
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
