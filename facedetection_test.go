package facedetection

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"sync"
	"testing"
)

// A hand-drawn face. Each digit represents a 3x3 block of gray pixels.
func testFace() *image.Gray {
	rows := []string{
		"4411111144",
		"4100000014",
		"4003553004",
		"4068888604",
		"4388888834",
		"4722772274",
		"4711771174",
		"4788778874",
		"4688558864",
		"4586446854",
		"4476226744",
		"4457887544",
		"4445665444",
	}
	const scale = 3
	img := image.NewGray(image.Rect(0, 0, len(rows[0])*scale, len(rows)*scale))
	for i := range img.Pix {
		x, y := i%img.Stride, i/img.Stride
		img.Pix[i] = (rows[y/scale][x/scale] - '0') * 28
	}
	return img
}

func TestDetect(t *testing.T) {
	t.Parallel()

	img := testFace()
	faces, err := Detect(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) != 1 {
		t.Fatalf("got %d faces, want 1", len(faces))
	}
	face := faces[0]
	if face.Confidence < 50 || face.Confidence > 100 || !image.Pt(15, 20).In(face.Rect) {
		t.Fatalf("unexpected face: %+v", face)
	}
	lm := face.Landmarks
	if lm[0].X >= lm[1].X || lm[3].X >= lm[4].X || lm[0].Y >= lm[2].Y || lm[2].Y >= lm[3].Y {
		t.Fatalf("unexpected landmarks: %v", lm)
	}

	// Translating the image should shift the results by exactly the same amount.
	offset := image.Pt(-30, 60)
	img.Rect = img.Rect.Add(offset)
	shifted, err := Detect(img)
	if err != nil {
		t.Fatal(err)
	}
	face.Rect = face.Rect.Add(offset)
	for i := range face.Landmarks {
		face.Landmarks[i] = face.Landmarks[i].Add(offset)
	}
	if len(shifted) != 1 || shifted[0] != face {
		t.Fatalf("got %+v, want %+v", shifted, face)
	}
}

func TestDetector(t *testing.T) {
	t.Parallel()

	d, err := NewDetector()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	img := testFace()
	blank := image.NewRGBA(image.Rect(0, 0, 96, 65))
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			src, want := image.Image(blank), 0
			if i%2 == 0 {
				src, want = img, 1
			}
			faces, err := d.Detect(src)
			if err != nil || len(faces) != want {
				t.Errorf("Detect(%T) = %v, %v, want %d faces", src, faces, err, want)
			}
		})
	}
	wg.Wait()

	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Detect(img); err == nil {
		t.Error("Detect succeeded after Close")
	}
}

func TestDetectInvalidImage(t *testing.T) {
	for _, img := range []image.Image{
		nil, &image.Gray{}, image.NewUniform(color.Black),
		&image.Gray{Rect: image.Rect(0, 0, 8192, 8192)},
	} {
		if _, err := Detect(img); err == nil {
			t.Errorf("Detect(%T) succeeded for invalid input", img)
		}
	}
}

func TestWriteBGR(t *testing.T) {
	parent := image.NewRGBA(image.Rect(0, 0, 6, 4))
	parent.SetRGBA(2, 1, color.RGBA{1, 2, 3, 255})
	parent.SetRGBA(2, 2, color.RGBA{4, 5, 6, 255})
	img := parent.SubImage(image.Rect(2, 1, 3, 3))
	// Hide RGBA64At to also exercise the fallback for custom image types.
	for _, src := range []image.Image{img, struct{ image.Image }{img}} {
		got := make([]byte, 6)
		writeBGR(got, src, src.Bounds())
		if want := []byte{3, 2, 1, 6, 5, 4}; !bytes.Equal(got, want) {
			t.Errorf("writeBGR(%T) = %v, want %v", src, got, want)
		}
	}
}

func TestDecodeFaces(t *testing.T) {
	// Two consecutive records, including a negative coordinate and a nonzero
	// padding field that must not be mistaken for the next confidence.
	var buf [resultBufferSize]byte
	binary.LittleEndian.PutUint32(buf[:], 2)
	for i, n := range []int16{90, -5, 10, 20, 30, -3, 15, 8, 15, 3, 20, 0, 25, 7, 26, -1, 70} {
		binary.LittleEndian.PutUint16(buf[4+2*i:], uint16(n))
	}
	faces, err := decodeFaces(buf[:], image.Point{})
	if err != nil {
		t.Fatal(err)
	}
	want := Face{
		Rect:       image.Rect(-5, 10, 15, 40),
		Confidence: 90,
		Landmarks:  [5]image.Point{{-3, 15}, {8, 15}, {3, 20}, {0, 25}, {7, 26}},
	}
	if len(faces) != 2 || faces[0] != want || faces[1].Confidence != 70 {
		t.Fatalf("unexpected faces: %+v", faces)
	}

	for _, short := range [][]byte{buf[:3], buf[:4+faceSize]} {
		if _, err := decodeFaces(short, image.Point{}); err == nil {
			t.Errorf("accepted truncated result of %d bytes", len(short))
		}
	}
	binary.LittleEndian.PutUint32(buf[:], maxFaces+1)
	if _, err := decodeFaces(buf[:], image.Point{}); err == nil {
		t.Error("accepted invalid face count")
	}
}
