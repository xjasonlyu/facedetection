package main

import (
	"image"
	"slices"
	"testing"

	"github.com/xjasonlyu/facedetection"
)

// detect returns the faces with a score above 0.5 that each library finds in
// the group photo.
func detect(t *testing.T, size image.Point) map[string][]facedetection.Face {
	t.Helper()
	img, err := loadImage("../testdata/group.jpg", size)
	if err != nil {
		t.Fatal(err)
	}
	found := make(map[string][]facedetection.Face)
	for _, l := range libraries {
		d, err := l.new()
		if err != nil {
			t.Fatal(err)
		}
		faces, err := d.Detect(img)
		if err != nil {
			t.Fatalf("%s: %v", l.name, err)
		}
		for _, f := range faces {
			if f.Score > 0.5 {
				found[l.name] = append(found[l.name], f)
			}
		}
	}
	return found
}

// The two builds of libfacedetection must agree, apart from rounding, or
// comparing their speed would be meaningless.
func TestSameFaces(t *testing.T) {
	for _, size := range sizes {
		found := detect(t, size)
		got, want := found["facedetection"], found["libfacedetection"]
		if len(got) != len(want) {
			t.Errorf("%v: got %+v, want %+v", size, got, want)
			continue
		}
		for _, w := range want {
			if !slices.ContainsFunc(got, func(g facedetection.Face) bool { return near(g.Rect, w.Rect) }) {
				t.Errorf("%v: no face at about %v: %+v", size, w.Rect, got)
			}
		}
	}
}

// near reports whether the edges of r and s are at most 1 pixel apart.
func near(r, s image.Rectangle) bool {
	return r.In(s.Inset(-1)) && s.In(r.Inset(-1))
}

func TestFindsFaces(t *testing.T) {
	found := detect(t, sizes[0])
	for _, name := range []string{"libfacedetection", "facedetection", "pigo"} {
		if n := len(found[name]); n < 8 {
			t.Errorf("%s: got %d faces, want at least 8", name, n)
		}
	}
}
