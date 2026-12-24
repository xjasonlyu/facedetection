package main

import (
	"image"
	"slices"
	"testing"

	"github.com/xjasonlyu/facedetection"
)

// detect returns the faces that each library finds with a score above 0.5.
func detect(t *testing.T, name string) map[string][]facedetection.Face {
	t.Helper()
	img, err := loadImage(name)
	if err != nil {
		t.Fatal(err)
	}
	found := make(map[string][]facedetection.Face)
	for _, lib := range libraries {
		d, err := lib.new()
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		faces, err := d.Detect(img)
		if err != nil {
			t.Fatalf("%s: %v", lib.name, err)
		}
		for _, f := range faces {
			if f.Score > 0.5 {
				found[lib.name] = append(found[lib.name], f)
			}
		}
	}
	return found
}

// Both builds of libfacedetection must agree for a fair comparison.
func TestSameFaces(t *testing.T) {
	for _, img := range images {
		found := detect(t, img.file)
		got, want := found["facedetection"], found["libfacedetection"]
		if len(got) != len(want) {
			t.Errorf("%s: got %+v, want %+v", img.file, got, want)
			continue
		}
		for _, w := range want {
			if !slices.ContainsFunc(got, func(g facedetection.Face) bool { return near(g.Rect, w.Rect) }) {
				t.Errorf("%s: no face at about %v: %+v", img.file, w.Rect, got)
			}
		}
	}
}

// near reports whether the edges of r and s are at most 1 pixel apart.
func near(r, s image.Rectangle) bool {
	return r.In(s.Inset(-1)) && s.In(r.Inset(-1))
}

func TestFindsFaces(t *testing.T) {
	found := detect(t, "astronaut_class_2013.jpg")
	for _, name := range []string{"libfacedetection", "facedetection", "pigo"} {
		if n := len(found[name]); n < 8 {
			t.Errorf("%s: got %d faces, want at least 8", name, n)
		}
	}
}
