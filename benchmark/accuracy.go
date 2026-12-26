package main

import (
	"archive/zip"
	"bufio"
	"cmp"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/xjasonlyu/facedetection"
)

const (
	imagesZip = "data/WIDER_val.zip"
	labelsZip = "data/wider_face_split.zip"
	imagesDir = "WIDER_val/images/"
	labelsTxt = "wider_face_split/wider_face_val_bbx_gt.txt"
)

type label struct {
	rect   image.Rectangle
	ignore bool
}

type photo struct {
	name   string
	labels []label
	faces  [][]facedetection.Face // by library
}

type heightRange struct {
	name     string
	min, max int // max is exclusive
}

var heightRanges = []heightRange{
	{"20–49 px", 20, 50},
	{"50–99 px", 50, 100},
	{"100 px or more", 100, math.MaxInt},
	{"All", 20, math.MaxInt},
}

func (r heightRange) contains(b image.Rectangle) bool {
	return r.min <= b.Dy() && b.Dy() < r.max
}

func runAccuracy() error {
	libs := slices.DeleteFunc(slices.Clone(libraries), func(lib library) bool { return lib.name == baseline })
	photos, err := readLabels()
	if err != nil {
		return err
	}
	if err := detectAll(photos, libs); err != nil {
		return err
	}

	fmt.Printf("WIDER FACE validation set, %d images\n", len(photos))
	for _, minIoU := range []float64{0.5, 0.3} {
		fmt.Printf("\n#### Average precision at IoU %v\n", minIoU)
		printAccuracy(photos, libs, minIoU, averagePrecision)
	}
	fmt.Println("\n#### Recall at 1 false positive per 10 images (IoU 0.5)")
	printAccuracy(photos, libs, 0.5, func(ds []detection, total int) float64 {
		return recallAt(ds, total, len(photos)/10)
	})
	return nil
}

func readLabels() ([]photo, error) {
	z, err := zip.OpenReader(labelsZip)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	f, err := z.Open(labelsTxt)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseLabels(f)
}

func parseLabels(r io.Reader) ([]photo, error) {
	var photos []photo
	br := bufio.NewReader(r)
	for {
		var p photo
		var n int
		if _, err := fmt.Fscan(br, &p.name, &n); err == io.EOF {
			return photos, nil
		} else if err != nil {
			return nil, err
		}
		for range max(n, 1) { // a photo without faces still has a line
			var x, y, w, h, invalid, skip int
			_, err := fmt.Fscan(br, &x, &y, &w, &h, &skip, &skip, &skip, &invalid, &skip, &skip)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p.name, err)
			}
			if n > 0 && w > 0 && h > 0 {
				p.labels = append(p.labels, label{image.Rect(x, y, x+w, y+h), invalid != 0})
			}
		}
		photos = append(photos, p)
	}
}

func detectAll(photos []photo, libs []library) error {
	z, err := zip.OpenReader(imagesZip)
	if err != nil {
		return err
	}
	defer z.Close()

	var wg sync.WaitGroup
	var next atomic.Int64
	errs := make(chan error, *flagThreads)
	for range *flagThreads {
		wg.Go(func() {
			// Intentionally not unlocked so that the OS thread carrying C++ TLS
			// is terminated when the goroutine exits.
			runtime.LockOSThread()
			if err := detectNext(photos, libs, &z.Reader, &next); err != nil {
				errs <- err
				next.Store(int64(len(photos))) // stop the others
			}
		})
	}
	wg.Wait()
	fmt.Fprint(os.Stderr, "\r\033[K")
	close(errs)
	return <-errs
}

func detectNext(photos []photo, libs []library, z *zip.Reader, next *atomic.Int64) error {
	detectors := make([]detector, len(libs))
	for i, lib := range libs {
		d, err := lib.new()
		if err != nil {
			return err
		}
		defer d.Close()
		detectors[i] = d
	}
	for {
		i := int(next.Add(1)) - 1
		if i >= len(photos) {
			return nil
		}
		if i%10 == 0 {
			fmt.Fprintf(os.Stderr, "\r\033[Kimage %d/%d", i, len(photos))
		}
		p := &photos[i]
		f, err := z.Open(imagesDir + p.name)
		if err != nil {
			return err
		}
		img, err := decodeImage(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", p.name, err)
		}
		p.faces = make([][]facedetection.Face, len(detectors))
		for j, d := range detectors {
			faces, err := d.Detect(img)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", p.name, libs[j].name, err)
			}
			p.faces[j] = faces
		}
	}
}

func printAccuracy(photos []photo, libs []library, minIoU float64, metric func([]detection, int) float64) {
	fmt.Print("\n| Face height | Faces |")
	for _, lib := range libs {
		fmt.Printf(" %s |", lib.name)
	}
	fmt.Println("\n|---|---:|" + strings.Repeat("---:|", len(libs)))
	for _, r := range heightRanges {
		var total int
		detections := make([][]detection, len(libs))
		for _, p := range photos {
			for _, lbl := range p.labels {
				if !lbl.ignore && r.contains(lbl.rect) {
					total++
				}
			}
			for i, faces := range p.faces {
				detections[i] = append(detections[i], match(faces, p.labels, r, minIoU)...)
			}
		}
		fmt.Printf("| %s | %d |", r.name, total)
		for _, ds := range detections {
			fmt.Printf(" %.1f%% |", 100*metric(ds, total))
		}
		fmt.Println()
	}
}

type detection struct {
	score   float64
	correct bool
}

// match leaves out faces whose label is ignored or outside r.
func match(faces []facedetection.Face, labels []label, r heightRange, minIoU float64) []detection {
	faces = slices.Clone(faces)
	slices.SortStableFunc(faces, func(a, b facedetection.Face) int { return cmp.Compare(b.Score, a.Score) })

	var ds []detection
	matched := make([]bool, len(labels))
	for _, f := range faces {
		best, bestIoU, ignored := -1, minIoU, false
		for i, lbl := range labels {
			v := iou(f.Rect, lbl.rect)
			if lbl.ignore || !r.contains(lbl.rect) {
				ignored = ignored || v >= minIoU
			} else if !matched[i] && (v > bestIoU || best < 0 && v == bestIoU) {
				best, bestIoU = i, v
			}
		}
		if best >= 0 {
			matched[best] = true
			ds = append(ds, detection{f.Score, true})
		} else if !ignored && r.contains(f.Rect) {
			ds = append(ds, detection{f.Score, false})
		}
	}
	return ds
}

func iou(a, b image.Rectangle) float64 {
	area := func(r image.Rectangle) float64 { return float64(r.Dx()) * float64(r.Dy()) }
	both := area(a.Intersect(b))
	if both == 0 {
		return 0
	}
	return both / (area(a) + area(b) - both)
}

type point struct{ correct, wrong int }

// curve returns the number of detections down to each distinct score.
func curve(ds []detection) []point {
	ds = slices.Clone(ds)
	slices.SortFunc(ds, func(a, b detection) int { return cmp.Compare(b.score, a.score) })
	var points []point
	var p point
	for i, d := range ds {
		if d.correct {
			p.correct++
		} else {
			p.wrong++
		}
		if i == len(ds)-1 || ds[i+1].score != d.score {
			points = append(points, p)
		}
	}
	return points
}

// averagePrecision returns the area under the precision-recall curve.
func averagePrecision(ds []detection, total int) float64 {
	if total == 0 {
		return 0
	}
	points := curve(ds)
	var sum, best float64
	for i, p := range slices.Backward(points) {
		best = max(best, float64(p.correct)/float64(p.correct+p.wrong))
		if i > 0 {
			p.correct -= points[i-1].correct
		}
		sum += best * float64(p.correct)
	}
	return sum / float64(total)
}

// recallAt returns the recall with at most maxWrong wrong detections.
func recallAt(ds []detection, total, maxWrong int) float64 {
	if total == 0 {
		return 0
	}
	var correct int
	for _, p := range curve(ds) {
		if p.wrong <= maxWrong {
			correct = p.correct
		}
	}
	return float64(correct) / float64(total)
}
