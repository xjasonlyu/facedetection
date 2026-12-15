package facedetection

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"os"
	"reflect"
	"slices"
	"sync"
	"testing"
)

// landmarks are the landmarks of the face drawn by newFace.
var landmarks = [5]image.Point{{39, 46}, {61, 46}, {50, 60}, {41, 71}, {59, 71}}

// newFace returns a drawing of a face.
func newFace() *image.Gray {
	img := image.NewGray(image.Rect(0, 0, 100, 100))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.Gray{0x80}), image.Point{}, draw.Src)
	for _, e := range []struct{ x, y, rx, ry, c int }{
		{50, 52, 27, 34, 0xd0}, // head
		{39, 46, 6, 3, 0x20},   // right eye
		{61, 46, 6, 3, 0x20},   // left eye
		{50, 60, 4, 3, 0x90},   // nose
		{50, 71, 11, 3, 0x50},  // mouth
	} {
		for y := -e.ry; y <= e.ry; y++ {
			for x := -e.rx; x <= e.rx; x++ {
				if x*x*e.ry*e.ry+y*y*e.rx*e.rx <= e.rx*e.rx*e.ry*e.ry {
					img.SetGray(e.x+x, e.y+y, color.Gray{uint8(e.c)})
				}
			}
		}
	}
	return img
}

// near reports whether p and q are at most 8 pixels apart in each direction.
func near(p, q image.Point) bool {
	d := p.Sub(q)
	return max(d.X, -d.X, d.Y, -d.Y) <= 8
}

// readImage returns the image in the named file.
func readImage(t *testing.T, name string) image.Image {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestDetect(t *testing.T) {
	for _, tt := range []struct {
		name      string
		img       image.Image
		rect      image.Rectangle
		landmarks [5]image.Point
	}{
		{"drawing", newFace(), image.Rect(23, 18, 77, 86), landmarks},
		{
			"photo",
			readImage(t, "testdata/astronaut.jpg"),
			image.Rect(174, 103, 263, 214),
			[5]image.Point{{197, 141}, {241, 141}, {217, 164}, {196, 181}, {234, 182}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			faces, err := Detect(tt.img)
			if err != nil {
				t.Fatal(err)
			}
			if len(faces) != 1 {
				t.Fatalf("got %d faces, want 1: %+v", len(faces), faces)
			}
			f := faces[0]
			if f.Score < 0.5 || f.Score > 1 {
				t.Errorf("Score = %v, want 0.5 to 1", f.Score)
			}
			if !near(f.Rect.Min, tt.rect.Min) || !near(f.Rect.Max, tt.rect.Max) {
				t.Errorf("Rect = %v, want about %v", f.Rect, tt.rect)
			}
			for i, want := range tt.landmarks {
				if got := f.Landmarks[i]; !near(got, want) {
					t.Errorf("Landmarks[%d] = %v, want about %v", i, got, want)
				}
			}
		})
	}
}

func TestDetectGroup(t *testing.T) {
	faces, err := Detect(readImage(t, "testdata/sample.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	noses := []image.Point{
		// Back row, from left to right.
		{116, 169}, {205, 146}, {294, 162}, {373, 148}, {455, 152}, {541, 164},
		// Front row, from left to right.
		{133, 249}, {259, 244}, {389, 247}, {502, 232},
	}
	if len(faces) != len(noses) {
		t.Errorf("got %d faces, want %d: %+v", len(faces), len(noses), faces)
	}
	for _, nose := range noses {
		if !slices.ContainsFunc(faces, func(f Face) bool {
			return f.Score >= 0.5 && nose.In(f.Rect) && near(f.Landmarks[2], nose)
		}) {
			t.Errorf("no face with its nose at about %v: %+v", nose, faces)
		}
	}
	if !slices.IsSortedFunc(faces, func(a, b Face) int { return cmp.Compare(b.Score, a.Score) }) {
		t.Errorf("faces are not in descending order of score: %+v", faces)
	}
}

func TestDetectNoFaces(t *testing.T) {
	faces, err := Detect(image.NewGray(image.Rect(0, 0, 100, 100)))
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) != 0 {
		t.Errorf("got %+v, want no faces", faces)
	}
}

func TestDetectEmptyImage(t *testing.T) {
	for _, img := range []image.Image{nil, new(image.Gray)} {
		if faces, err := Detect(img); err == nil {
			t.Errorf("Detect(%v) = %+v, want an error", img, faces)
		}
	}
}

func TestDetectImageSize(t *testing.T) {
	for _, tt := range []struct {
		w, h int
		ok   bool
	}{
		{32767, 1, true},
		{1, 32767, true},
		{32768, 1, false},
		{1, 32768, false},
	} {
		_, err := Detect(image.NewGray(image.Rect(0, 0, tt.w, tt.h)))
		if ok := err == nil; ok != tt.ok {
			t.Errorf("%dx%d: got error %v, want success = %v", tt.w, tt.h, err, tt.ok)
		}
	}
}

func TestDetectBoundsOffset(t *testing.T) {
	img := newFace()
	want, err := Detect(img)
	if err != nil {
		t.Fatal(err)
	}
	offset := image.Pt(-30, 70)
	for i := range want {
		want[i].Rect = want[i].Rect.Add(offset)
		for j := range want[i].Landmarks {
			want[i].Landmarks[j] = want[i].Landmarks[j].Add(offset)
		}
	}

	img.Rect = img.Rect.Add(offset)
	got, err := Detect(img)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDetectConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if faces, err := Detect(newFace()); err != nil || len(faces) != 1 {
				t.Errorf("got %+v, %v, want 1 face", faces, err)
			}
		})
	}
	wg.Wait()
}

func TestWriteBGR(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.SetRGBA(1, 1, color.RGBA{1, 2, 3, 255})
	img.SetRGBA(2, 1, color.RGBA{4, 5, 6, 255})
	img.SetRGBA(1, 2, color.RGBA{7, 8, 9, 255})
	img.SetRGBA(2, 2, color.RGBA{10, 11, 12, 255})

	got := make([]byte, 12)
	writeBGR(got, img.SubImage(image.Rect(1, 1, 3, 3)))
	if want := []byte{3, 2, 1, 6, 5, 4, 9, 8, 7, 12, 11, 10}; !bytes.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestParseFaces(t *testing.T) {
	buf := make([]byte, resultSize)
	for i, v := range []int16{
		2, 0, // number of faces
		90, -5, 10, 20, 30, 1, 15, 9, 16, 5, 20, 2, 25, 8, 26, -1,
		50, 60, 40, 25, 35, 65, 45, 75, 46, 70, 50, 66, 55, 74, 56, -1,
	} {
		binary.LittleEndian.PutUint16(buf[2*i:], uint16(v))
	}

	got, err := parseFaces(buf, image.Pt(100, 200))
	if err != nil {
		t.Fatal(err)
	}
	want := []Face{{
		Score:     0.9,
		Rect:      image.Rect(95, 210, 115, 240),
		Landmarks: [5]image.Point{{101, 215}, {109, 216}, {105, 220}, {102, 225}, {108, 226}},
	}, {
		Score:     0.5,
		Rect:      image.Rect(160, 240, 185, 275),
		Landmarks: [5]image.Point{{165, 245}, {175, 246}, {170, 250}, {166, 255}, {174, 256}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// newTestDetector returns a new detector that is closed when the test ends.
func newTestDetector(t *testing.T) *detector {
	t.Helper()
	d, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d.(*detector)
}

func TestDetectorReuse(t *testing.T) {
	d := newTestDetector(t)

	// Images must not affect the results of the next ones, whatever their size.
	// The memory must stop growing after a few rounds.
	var size uint32
	for i := range 20 {
		for _, img := range []image.Image{
			newFace(),
			image.NewGray(image.Rect(0, 0, 200, 150)),
			newFace().SubImage(image.Rect(10, 5, 90, 95)),
		} {
			want, err := Detect(img)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.Detect(img)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("round %d: got %+v, want %+v", i, got, want)
			}
		}
		if i == 4 {
			size = d.mod.Memory().Size()
		}
	}
	if got := d.mod.Memory().Size(); got != size {
		t.Errorf("memory grew from %d to %d bytes", size, got)
	}
}

func TestDetectorAfterError(t *testing.T) {
	d := newTestDetector(t)

	// An invalid image must not close the detector.
	if faces, err := d.Detect(nil); err == nil {
		t.Fatalf("got %+v, want an error", faces)
	}
	if faces, err := d.Detect(newFace()); err != nil || len(faces) != 1 {
		t.Fatalf("got %+v, %v, want 1 face", faces, err)
	}

	// Corrupt the module's memory. The next call must fail and close the detector.
	buf, _ := d.mod.Memory().Read(0, d.mod.Memory().Size())
	for i := range buf {
		buf[i] = 0xff
	}
	if faces, err := d.Detect(newFace()); err == nil {
		t.Fatalf("got %+v, want an error", faces)
	}
	if !d.mod.IsClosed() {
		t.Error("the detector is not closed")
	}
	if faces, err := d.Detect(newFace()); err == nil {
		t.Errorf("got %+v, want an error", faces)
	}
}

func TestDetectorPanic(t *testing.T) {
	d := newTestDetector(t)

	// Reading the pixels of this image panics, because it has none.
	img := &image.Gray{Stride: 100, Rect: image.Rect(0, 0, 100, 100)}
	if faces, err := d.Detect(img); err == nil {
		t.Errorf("got %+v, want an error", faces)
	}
	if !d.mod.IsClosed() {
		t.Error("the detector is not closed")
	}
}

func TestDetectorClose(t *testing.T) {
	d := newTestDetector(t)
	for range 2 {
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if faces, err := d.Detect(newFace()); err == nil {
		t.Errorf("got %+v, want an error", faces)
	}
}
