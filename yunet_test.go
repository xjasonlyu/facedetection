package yunet

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

// readImage returns the JPEG image in the named file.
func readImage(t testing.TB, name string) image.Image {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// mustDetect returns the faces that Detect finds in img.
func mustDetect(t *testing.T, img image.Image) []Face {
	t.Helper()
	faces, err := Detect(img)
	if err != nil {
		t.Fatal(err)
	}
	return faces
}

// newTestDetector returns a new detector that is closed when the test ends.
func newTestDetector(t testing.TB) *Detector {
	t.Helper()
	d, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

// near reports whether p and q are at most 4 pixels apart.
func near(p, q image.Point) bool {
	d := p.Sub(q)
	return d.X*d.X+d.Y*d.Y <= 4*4
}

func TestDetect(t *testing.T) {
	want := Face{
		Rect: image.Rect(99, 72, 227, 219),
		Landmarks: Landmarks{
			RightEye:         image.Pt(134, 126),
			LeftEye:          image.Pt(192, 129),
			NoseTip:          image.Pt(162, 157),
			RightMouthCorner: image.Pt(134, 179),
			LeftMouthCorner:  image.Pt(185, 182),
		},
	}

	faces := mustDetect(t, readImage(t, "testdata/astronaut.jpg"))
	if len(faces) != 1 {
		t.Fatalf("got %d faces, want 1: %+v", len(faces), faces)
	}
	got := faces[0]
	if got.Score < 0.9 || got.Score > 1 {
		t.Errorf("Score = %v, want 0.9 to 1", got.Score)
	}
	if !near(got.Rect.Min, want.Rect.Min) || !near(got.Rect.Max, want.Rect.Max) {
		t.Errorf("Rect = %v, want about %v", got.Rect, want.Rect)
	}
	for _, p := range []struct {
		name      string
		got, want image.Point
	}{
		{"RightEye", got.Landmarks.RightEye, want.Landmarks.RightEye},
		{"LeftEye", got.Landmarks.LeftEye, want.Landmarks.LeftEye},
		{"NoseTip", got.Landmarks.NoseTip, want.Landmarks.NoseTip},
		{"RightMouthCorner", got.Landmarks.RightMouthCorner, want.Landmarks.RightMouthCorner},
		{"LeftMouthCorner", got.Landmarks.LeftMouthCorner, want.Landmarks.LeftMouthCorner},
	} {
		if !near(p.got, p.want) {
			t.Errorf("Landmarks.%s = %v, want about %v", p.name, p.got, p.want)
		}
	}
}

func TestDetectGroup(t *testing.T) {
	noses := []image.Point{
		{98, 105}, {223, 73}, {325, 64}, {446, 68}, {536, 97}, // back row
		{165, 162}, {288, 160}, {412, 160}, // front row
	}

	faces := mustDetect(t, readImage(t, "testdata/astronaut_class_2013.jpg"))
	if len(faces) != len(noses) {
		t.Errorf("got %d faces, want %d: %+v", len(faces), len(noses), faces)
	}
	for _, nose := range noses {
		i := slices.IndexFunc(faces, func(f Face) bool { return near(f.Landmarks.NoseTip, nose) })
		if i < 0 {
			t.Errorf("no face with its nose at about %v: %+v", nose, faces)
			continue
		}
		if f := faces[i]; f.Score < 0.8 || !nose.In(f.Rect) {
			t.Errorf("got %+v, want a score of at least 0.8 and a Rect around %v", f, nose)
		}
	}
	if !slices.IsSortedFunc(faces, func(a, b Face) int { return cmp.Compare(b.Score, a.Score) }) {
		t.Errorf("faces are not in descending order of score: %+v", faces)
	}
}

// A photo of many people has small faces that are close together.
func TestDetectCrowd(t *testing.T) {
	faces := mustDetect(t, readImage(t, "testdata/astronaut_class_1998.jpg"))
	if len(faces) != 31 {
		t.Errorf("got %d faces, want 31: %+v", len(faces), faces)
	}
	for _, f := range faces {
		if nose := f.Landmarks.NoseTip; f.Score < 0.8 || !nose.In(f.Rect) {
			t.Errorf("got %+v, want a score of at least 0.8 and a Rect around the nose", f)
		}
	}
}

func TestDetectNoFaces(t *testing.T) {
	faces := mustDetect(t, image.NewGray(image.Rect(0, 0, 100, 100)))
	if len(faces) != 0 {
		t.Errorf("got %+v, want no faces", faces)
	}
}

func TestDetectImageSize(t *testing.T) {
	tests := []struct {
		name    string
		img     image.Image
		wantErr error
	}{
		{"nil", nil, ErrEmptyImage},
		{"empty", image.NewGray(image.Rect(0, 0, 0, 0)), ErrEmptyImage},
		{"widest", image.NewGray(image.Rect(0, 0, 32767, 1)), nil},
		{"tallest", image.NewGray(image.Rect(0, 0, 1, 32767)), nil},
		{"too wide", image.NewGray(image.Rect(0, 0, 32768, 1)), ErrImageTooLarge},
		{"too tall", image.NewGray(image.Rect(0, 0, 1, 32768)), ErrImageTooLarge},
		{"too many pixels", &image.Gray{Rect: image.Rect(0, 0, 8192, 4065)}, ErrImageTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Detect(tt.img)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// The largest images that the module can process must not be rejected.
func TestCheckImageLargest(t *testing.T) {
	img := &image.Gray{Rect: image.Rect(0, 0, 8192, 4064)}
	if err := checkImage(img); err != nil {
		t.Errorf("got error %v, want nil", err)
	}
}

// The coordinates of a face must be relative to the origin of the image, even
// if its bounds do not start there.
func TestDetectBoundsOffset(t *testing.T) {
	img := readImage(t, "testdata/astronaut.jpg")
	offset := image.Pt(-30, 70)
	moved := image.NewRGBA(img.Bounds().Add(offset))
	draw.Draw(moved, moved.Rect, img, img.Bounds().Min, draw.Src)

	want := mustDetect(t, img)
	for i := range want {
		f := &want[i]
		f.Rect = f.Rect.Add(offset)
		lm := f.Landmarks
		f.Landmarks = Landmarks{
			RightEye:         lm.RightEye.Add(offset),
			LeftEye:          lm.LeftEye.Add(offset),
			NoseTip:          lm.NoseTip.Add(offset),
			RightMouthCorner: lm.RightMouthCorner.Add(offset),
			LeftMouthCorner:  lm.LeftMouthCorner.Add(offset),
		}
	}
	if got := mustDetect(t, moved); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDetectConcurrent(t *testing.T) {
	img := readImage(t, "testdata/astronaut.jpg")
	want := mustDetect(t, img)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			got, err := Detect(img)
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("got %+v, %v, want %+v", got, err, want)
			}
		})
	}
	wg.Wait()
}

// An image must not affect the results for the next ones, whatever their size.
func TestDetectorReuse(t *testing.T) {
	d := newTestDetector(t)
	sample := readImage(t, "testdata/astronaut.jpg")
	for i, img := range []image.Image{
		sample,
		image.NewGray(image.Rect(0, 0, 100, 100)),
		sample,
		image.NewGray(image.Rect(0, 0, 800, 600)),
		sample,
	} {
		got, err := d.Detect(img)
		if err != nil {
			t.Fatal(err)
		}
		if want := mustDetect(t, img); !slices.Equal(got, want) {
			t.Errorf("image %d: got %+v, want %+v", i, got, want)
		}
	}
}

// The memory of a detector must stop growing after a few rounds, even if the
// size of the images varies.
func TestDetectorMemory(t *testing.T) {
	d := newTestDetector(t)
	images := []image.Image{
		readImage(t, "testdata/astronaut.jpg"),
		image.NewGray(image.Rect(0, 0, 100, 100)),
		image.NewGray(image.Rect(0, 0, 400, 300)),
	}
	detect := func(rounds int) uint32 {
		for range rounds {
			for _, img := range images {
				if _, err := d.Detect(img); err != nil {
					t.Fatal(err)
				}
			}
		}
		return d.mod.Memory().Size()
	}

	before := detect(5)
	if after := detect(20); after != before {
		t.Errorf("memory grew from %d to %d bytes", before, after)
	}
}

// An invalid image must not close the detector or affect the next results.
func TestDetectorInvalidImage(t *testing.T) {
	d := newTestDetector(t)
	if _, err := d.Detect(nil); !errors.Is(err, ErrEmptyImage) {
		t.Errorf("Detect(nil): got error %v, want %v", err, ErrEmptyImage)
	}
	large := &image.Gray{Rect: image.Rect(0, 0, 32768, 1)}
	if _, err := d.Detect(large); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("Detect(large): got error %v, want %v", err, ErrImageTooLarge)
	}

	img := readImage(t, "testdata/astronaut.jpg")
	got, err := d.Detect(img)
	if err != nil {
		t.Fatal(err)
	}
	if want := mustDetect(t, img); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// A trap in the module must close the detector.
func TestDetectorTrap(t *testing.T) {
	d := newTestDetector(t)
	img := readImage(t, "testdata/astronaut.jpg")
	if _, err := d.Detect(img); err != nil {
		t.Fatal(err)
	}

	// Corrupt the memory of the module to make the next call fail.
	mem, _ := d.mod.Memory().Read(0, d.mod.Memory().Size())
	for i := range mem {
		mem[i] = 0xff
	}
	if _, err := d.Detect(img); err == nil {
		t.Error("Detect succeeded, want an error")
	}
	if _, err := d.Detect(img); !errors.Is(err, ErrClosed) {
		t.Errorf("Detect after a trap: got error %v, want %v", err, ErrClosed)
	}
}

// A panic while reading an image must be returned as an error and close the
// detector.
func TestDetectorPanic(t *testing.T) {
	// These images have no pixels.
	for _, img := range []image.Image{
		&image.Gray{Stride: 100, Rect: image.Rect(0, 0, 100, 100)},
		&image.RGBA{Stride: 400, Rect: image.Rect(0, 0, 100, 100)},
	} {
		d := newTestDetector(t)
		if _, err := d.Detect(img); err == nil {
			t.Errorf("%T: Detect succeeded, want an error", img)
		}
		if _, err := d.Detect(img); !errors.Is(err, ErrClosed) {
			t.Errorf("%T: Detect after a panic: got error %v, want %v", img, err, ErrClosed)
		}
	}
}

func TestDetectorClose(t *testing.T) {
	d := newTestDetector(t)
	mod := d.mod
	for range 2 {
		if err := d.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if !mod.IsClosed() {
		t.Error("the module is not closed")
	}
	for _, img := range []image.Image{readImage(t, "testdata/astronaut.jpg"), nil} {
		if _, err := d.Detect(img); !errors.Is(err, ErrClosed) {
			t.Errorf("Detect after Close: got error %v, want %v", err, ErrClosed)
		}
	}
}

func TestDetectorCleanup(t *testing.T) {
	d, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Detect(image.NewGray(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	mod := d.mod
	runtime.GC()
	if mod.IsClosed() {
		t.Fatal("the module was closed while the detector was reachable")
	}
	runtime.KeepAlive(d)

	// d is unreachable from here on.
	for deadline := time.Now().Add(10 * time.Second); !mod.IsClosed(); {
		if time.Now().After(deadline) {
			t.Fatal("the module was not closed after the detector became unreachable")
		}
		runtime.GC()
		time.Sleep(time.Millisecond)
	}
}

// A copy must stay usable after the original is garbage collected.
func TestDetectorCopy(t *testing.T) {
	d, err := New()
	if err != nil {
		t.Fatal(err)
	}
	c := *d
	defer c.Close()

	// d is unreachable from here on.
	for range 10 {
		runtime.GC()
		time.Sleep(time.Millisecond)
	}
	if c.mod.IsClosed() {
		t.Fatal("the module was closed while a copy was reachable")
	}
	if _, err := c.Detect(image.NewGray(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
}

// Reassigning a Detector while it reads an image must not affect which module
// is closed.
func TestDetectorReassign(t *testing.T) {
	other := newTestDetector(t)
	tests := []struct {
		name string
		next Detector
	}{
		{"other", *other},
		{"zero", Detector{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newTestDetector(t)
			c := *d
			img := hookImage{image.NewGray(image.Rect(0, 0, 100, 100)), func() {
				c = tt.next
				panic("cannot read pixel")
			}}
			if _, err := c.Detect(img); err == nil {
				t.Error("Detect succeeded, want an error")
			}
			if d.mod != nil {
				t.Error("the detector in use was not closed")
			}
			if other.mod == nil {
				t.Error("another detector was closed")
			}
		})
	}
}

func TestDetectorZeroValue(t *testing.T) {
	var d Detector
	if _, err := d.Detect(image.NewGray(image.Rect(0, 0, 10, 10))); !errors.Is(err, ErrClosed) {
		t.Errorf("Detect on zero Detector: got error %v, want %v", err, ErrClosed)
	}
	if err := d.Close(); err != nil {
		t.Errorf("Close on zero Detector: got error %v, want nil", err)
	}
}

func TestDetectorCloseWhileDetecting(t *testing.T) {
	d := newTestDetector(t)
	closed := make(chan struct{})
	closeDetector := sync.OnceFunc(func() {
		go func() {
			defer close(closed)
			if err := d.Close(); err != nil {
				t.Error(err)
			}
		}()
		select {
		case <-closed:
			t.Error("Close returned before Detect")
		case <-time.After(50 * time.Millisecond):
		}
	})

	img := hookImage{image.NewGray(image.Rect(0, 0, 100, 100)), closeDetector}
	if _, err := d.Detect(img); err != nil {
		t.Fatal(err)
	}
	<-closed
}

type hookImage struct {
	image.Image
	onAt func()
}

func (h hookImage) At(x, y int) color.Color {
	h.onAt()
	return h.Image.At(x, y)
}

func TestWriteBGR(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.SetRGBA(1, 1, color.RGBA{1, 2, 3, 255})
	img.SetRGBA(2, 1, color.RGBA{4, 5, 6, 255})
	img.SetRGBA(1, 2, color.RGBA{7, 8, 9, 255})
	img.SetRGBA(2, 2, color.RGBA{10, 11, 12, 128})
	sub := img.SubImage(image.Rect(1, 1, 3, 3))
	want := []byte{3, 2, 1, 6, 5, 4, 9, 8, 7, 12, 11, 10}

	tests := []struct {
		name string
		img  image.Image
	}{
		{"RGBA", sub},
		{"other", struct{ image.Image }{sub}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := make([]byte, 12)
			writeBGR(got, tt.img)
			if !bytes.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestParseFaces(t *testing.T) {
	buf, err := binary.Append(nil, binary.LittleEndian, []int16{
		2, 0, // number of faces
		90, -5, 10, 20, 30, 1, 15, 9, 16, 5, 20, 2, 25, 8, 26, -1,
		50, 60, 40, 25, 35, 65, 45, 75, 46, 70, 50, 66, 55, 74, 56, -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []Face{
		{
			Score: 0.9,
			Rect:  image.Rect(95, 210, 115, 240),
			Landmarks: Landmarks{
				RightEye:         image.Pt(101, 215),
				LeftEye:          image.Pt(109, 216),
				NoseTip:          image.Pt(105, 220),
				RightMouthCorner: image.Pt(102, 225),
				LeftMouthCorner:  image.Pt(108, 226),
			},
		},
		{
			Score: 0.5,
			Rect:  image.Rect(160, 240, 185, 275),
			Landmarks: Landmarks{
				RightEye:         image.Pt(165, 245),
				LeftEye:          image.Pt(175, 246),
				NoseTip:          image.Pt(170, 250),
				RightMouthCorner: image.Pt(166, 255),
				LeftMouthCorner:  image.Pt(174, 256),
			},
		},
	}

	got, err := parseFaces(buf, image.Pt(100, 200))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseFacesLimit(t *testing.T) {
	buf := make([]byte, resultBufSize)

	binary.LittleEndian.PutUint32(buf, maxFaces)
	faces, err := parseFaces(buf, image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) != maxFaces {
		t.Errorf("got %d faces, want %d", len(faces), maxFaces)
	}

	binary.LittleEndian.PutUint32(buf, maxFaces+1)
	if _, err := parseFaces(buf, image.Point{}); err == nil {
		t.Error("parseFaces succeeded with too many faces, want an error")
	}
}
