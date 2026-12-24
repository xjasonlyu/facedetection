package main

import (
	"image"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/xjasonlyu/facedetection"
)

func TestParseLabels(t *testing.T) {
	photos, err := parseLabels(strings.NewReader(`a/1.jpg
3
10 20 30 40 0 0 0 0 0 0 
1 2 3 4 0 0 0 1 0 0 
10 20 0 30 0 0 0 0 0 0 
b/2.jpg
0
0 0 0 0 0 0 0 0 0 0 
c/3.jpg
1
5 6 7 8 0 0 0 0 0 0 
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []photo{
		{name: "a/1.jpg", labels: []label{{image.Rect(10, 20, 40, 60), false}, {image.Rect(1, 2, 4, 6), true}}},
		{name: "b/2.jpg"},
		{name: "c/3.jpg", labels: []label{{image.Rect(5, 6, 12, 14), false}}},
	}
	if !reflect.DeepEqual(photos, want) {
		t.Errorf("got %+v, want %+v", photos, want)
	}
	if _, err := parseLabels(strings.NewReader("a/1.jpg\n2\n10 20 30 40 0 0 0 0 0 0\n")); err == nil {
		t.Error("parsing a truncated file succeeded, want an error")
	}
}

func TestIoU(t *testing.T) {
	a := image.Rect(0, 0, 10, 10)
	tests := []struct {
		b    image.Rectangle
		want float64
	}{
		{a, 1},
		{image.Rect(0, 0, 10, 5), 0.5},
		{image.Rect(5, 0, 15, 10), 1.0 / 3},
		{image.Rect(10, 0, 20, 10), 0},
		{image.Rect(20, 20, 30, 30), 0},
	}
	for _, tt := range tests {
		if got := iou(a, tt.b); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("iou(%v, %v) = %v, want %v", a, tt.b, got, tt.want)
		}
	}
}

func TestMatch(t *testing.T) {
	square := func(x, size int) image.Rectangle { return image.Rect(x, 0, x+size, size) }
	labels := []label{
		{square(0, 30), false},
		{square(100, 30), true},
		{square(200, 10), false},
		{square(300, 60), false},
		{square(600, 48), false},
	}
	faces := []facedetection.Face{
		{Score: 0.7, Rect: square(1, 30)},    // duplicate of the next one
		{Score: 0.9, Rect: square(0, 30)},    // correct
		{Score: 0.85, Rect: square(600, 52)}, // outside r, but matches a label in r
		{Score: 0.8, Rect: square(100, 30)},  // ignored label
		{Score: 0.6, Rect: square(200, 10)},  // label is too small
		{Score: 0.5, Rect: square(300, 60)},  // label is too large
		{Score: 0.4, Rect: square(400, 30)},  // no label
		{Score: 0.3, Rect: square(500, 10)},  // no label and too small
	}
	got := match(faces, labels, heightRange{min: 20, max: 50}, 0.5)
	want := []detection{{0.9, true}, {0.85, true}, {0.7, false}, {0.4, false}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestMetrics(t *testing.T) {
	ds := []detection{{0.6, true}, {0.9, true}, {0.6, false}, {0.8, false}, {0.7, true}}
	// The precision is 1, 1/2, 2/3, and 3/5, and the recall 1/4, 1/4, 2/4, and 3/4.
	want := 0.25*1 + 0.25*2/3 + 0.25*3/5
	if got := averagePrecision(ds, 4); math.Abs(got-want) > 1e-9 {
		t.Errorf("averagePrecision = %v, want %v", got, want)
	}
	for maxWrong, want := range []float64{0.25, 0.5, 0.75} {
		if got := recallAt(ds, 4, maxWrong); got != want {
			t.Errorf("recallAt %d = %v, want %v", maxWrong, got, want)
		}
	}
	if got := averagePrecision(nil, 4); got != 0 {
		t.Errorf("averagePrecision without detections = %v, want 0", got)
	}
	if got := averagePrecision(nil, 0); got != 0 {
		t.Errorf("averagePrecision without labels = %v, want 0", got)
	}
	if got := recallAt(nil, 0, 0); got != 0 {
		t.Errorf("recallAt without labels = %v, want 0", got)
	}
}
