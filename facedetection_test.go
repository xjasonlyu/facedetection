package facedetection

import (
	"image"
	"image/draw"
	"image/png"
	"os"
	"reflect"
	"sync"
	"testing"
)

// loadFaces returns a photo of two people, which is video-001.png from the
// tests of Go's image package.
func loadFaces(t *testing.T) image.Image {
	t.Helper()
	f, err := os.Open("testdata/faces.png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestDetect(t *testing.T) {
	faces, err := Detect(loadFaces(t))
	if err != nil {
		t.Fatal(err)
	}

	// Anything else that is detected must score low.
	var found []Face
	for _, f := range faces {
		if f.Score < 0 || f.Score > 1 {
			t.Errorf("score %v is not from 0 to 1", f.Score)
		}
		if f.Score >= 0.5 {
			found = append(found, f)
		}
	}

	noses := []image.Point{{29, 33}, {124, 28}}
	if len(found) != len(noses) {
		t.Fatalf("got %d faces, want %d: %+v", len(found), len(noses), found)
	}
	for _, nose := range noses {
		near := image.Rectangle{Min: nose, Max: nose}.Inset(-3)
		ok := false
		for _, f := range found {
			ok = ok || nose.In(f.Rect) && f.Landmarks[2].In(near)
		}
		if !ok {
			t.Errorf("no face with its nose near %v: %+v", nose, found)
		}
	}

	// Both people are upright and facing the camera.
	for _, f := range found {
		rightEye, leftEye, nose := f.Landmarks[0], f.Landmarks[1], f.Landmarks[2]
		rightMouth, leftMouth := f.Landmarks[3], f.Landmarks[4]
		if rightEye.X >= leftEye.X || rightMouth.X >= leftMouth.X ||
			rightEye.Y >= nose.Y || leftEye.Y >= nose.Y ||
			nose.Y >= rightMouth.Y || nose.Y >= leftMouth.Y {
			t.Errorf("landmarks are out of order: %v", f.Landmarks)
		}
	}
}

func TestDetectNoFaces(t *testing.T) {
	faces, err := Detect(image.NewRGBA(image.Rect(0, 0, 320, 240)))
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) != 0 {
		t.Errorf("got %+v, want no faces", faces)
	}
}

func TestDetectEmptyImage(t *testing.T) {
	for _, img := range []image.Image{nil, image.NewRGBA(image.Rectangle{})} {
		if faces, err := Detect(img); err == nil {
			t.Errorf("Detect(%v) = %+v, want an error", img, faces)
		}
	}
}

func TestDetectBoundsOffset(t *testing.T) {
	img := loadFaces(t)
	want, err := Detect(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(want) == 0 {
		t.Fatal("got no faces")
	}
	offset := image.Pt(40, 70)
	for i := range want {
		want[i].Rect = want[i].Rect.Add(offset)
		for j := range want[i].Landmarks {
			want[i].Landmarks[j] = want[i].Landmarks[j].Add(offset)
		}
	}

	// Crop the same pixels out of a larger image.
	canvas := image.NewRGBA(image.Rect(0, 0, 300, 300))
	crop := img.Bounds().Add(offset)
	draw.Draw(canvas, crop, img, img.Bounds().Min, draw.Src)
	got, err := Detect(canvas.SubImage(crop))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDetectConcurrent(t *testing.T) {
	d, err := NewDetector()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	for _, tt := range []struct {
		name   string
		detect func(image.Image) ([]Face, error)
	}{
		{"Detect", Detect},
		{"Detector", d.Detect},
	} {
		t.Run(tt.name, func(t *testing.T) {
			img := loadFaces(t)
			var (
				wg      sync.WaitGroup
				results [8][]Face
				errs    [8]error
			)
			for i := range results {
				wg.Add(1)
				go func() {
					defer wg.Done()
					results[i], errs[i] = tt.detect(img)
				}()
			}
			wg.Wait()

			want, err := Detect(img)
			if err != nil {
				t.Fatal(err)
			}
			for i := range results {
				if errs[i] != nil {
					t.Errorf("call %d: %v", i, errs[i])
				} else if !reflect.DeepEqual(results[i], want) {
					t.Errorf("call %d: got %+v, want %+v", i, results[i], want)
				}
			}
		})
	}
}

func TestDetectorReuse(t *testing.T) {
	d, err := NewDetector()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Nothing must be left over from the previous images, whatever their size.
	faces := loadFaces(t)
	images := []image.Image{
		faces,
		image.NewRGBA(image.Rect(0, 0, 320, 240)),
		faces.(interface {
			SubImage(image.Rectangle) image.Image
		}).SubImage(image.Rect(0, 0, 75, 103)),
		faces,
	}
	for i, img := range images {
		want, err := Detect(img)
		if err != nil {
			t.Fatal(err)
		}
		got, err := d.Detect(img)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("image %d: got %+v, want %+v", i, got, want)
		}
	}

	// The buffers of each call must be freed, so memory must stop growing.
	size := d.instance.mod.Memory().Size()
	for range 50 {
		if _, err := d.Detect(faces); err != nil {
			t.Fatal(err)
		}
	}
	if got := d.instance.mod.Memory().Size(); got != size {
		t.Errorf("memory grew from %d to %d bytes", size, got)
	}
}

func TestDetectorAfterError(t *testing.T) {
	d, err := NewDetector()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Break the instance, as running out of memory would.
	d.instance.close()
	img := loadFaces(t)
	if faces, err := d.Detect(img); err == nil {
		t.Fatalf("got %+v, want an error", faces)
	}

	faces, err := d.Detect(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) == 0 {
		t.Error("got no faces")
	}
}

func TestDetectorClose(t *testing.T) {
	d, err := NewDetector()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if faces, err := d.Detect(loadFaces(t)); err == nil {
		t.Errorf("got %+v, want an error", faces)
	}
}
