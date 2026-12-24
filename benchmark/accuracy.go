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

// A heightRange limits the evaluation to faces of min to max-1 pixels.
type heightRange struct {
	name     string
	min, max int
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
	libs := slices.DeleteFunc(slices.Clone(libraries), func(l library) bool { return l.name == baseline })
	photos, err := readLabels()
	if err != nil {
		return err
	}
	if err := detectAll(photos, libs); err != nil {
		return err
	}

	fmt.Printf("WIDER FACE validation set, %d images\n", len(photos))
	for _, minIoU := range []float64{0.5, 0.3} {
		fmt.Printf("\n### Average precision at IoU %v\n", minIoU)
		printAccuracy(photos, libs, minIoU, averagePrecision)
	}
	fmt.Println("\n### Recall at 1 false positive per 10 images")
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

// parseLabels reads a file name, the number of faces, and one line per face for
// each image. An image without faces still has one line.
func parseLabels(r io.Reader) ([]photo, error) {
	var photos []photo
	s := bufio.NewScanner(r)
	for s.Scan() {
		p := photo{name: strings.TrimSpace(s.Text())}
		if p.name == "" {
			continue
		}
		var n int
		s.Scan()
		if _, err := fmt.Sscan(s.Text(), &n); err != nil {
			return nil, fmt.Errorf("%s: %w", p.name, err)
		}
		for range max(n, 1) {
			s.Scan()
			var x, y, w, h, blur, expression, illumination, invalid int
			_, err := fmt.Sscan(s.Text(), &x, &y, &w, &h, &blur, &expression, &illumination, &invalid)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p.name, err)
			}
			if n > 0 {
				p.labels = append(p.labels, label{image.Rect(x, y, x+w, y+h), invalid != 0})
			}
		}
		photos = append(photos, p)
	}
	return photos, s.Err()
}

func detectAll(photos []photo, libs []library) error {
	z, err := zip.OpenReader(imagesZip)
	if err != nil {
		return err
	}
	defer z.Close()

	var wg sync.WaitGroup
	var next atomic.Int64
	errs := make(chan error, *threads)
	for range *threads {
		wg.Go(func() {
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

// detectNext processes photos until none are left.
func detectNext(photos []photo, libs []library, z *zip.Reader, next *atomic.Int64) error {
	detectors := make([]detector, len(libs))
	for i, l := range libs {
		var err error
		if detectors[i], err = l.new(); err != nil {
			return err
		}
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
		for j, d := range detectors {
			faces, err := d.Detect(img)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", p.name, libs[j].name, err)
			}
			p.faces = append(p.faces, faces)
		}
	}
}

func printAccuracy(photos []photo, libs []library, minIoU float64, metric func([]detection, int) float64) {
	fmt.Print("\n| Face height | Faces |")
	for _, l := range libs {
		fmt.Printf(" %s |", l.name)
	}
	fmt.Println("\n|---|---:|" + strings.Repeat("---:|", len(libs)))
	for _, r := range heightRanges {
		var total int
		detections := make([][]detection, len(libs))
		for _, p := range photos {
			for _, l := range p.labels {
				if !l.ignore && r.contains(l.rect) {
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

// match compares the faces found in an image with its labels. Each label counts
// once, for the face with the highest score. Faces are left out if they match
// an ignored label, or match nothing and are outside r.
func match(faces []facedetection.Face, labels []label, r heightRange, minIoU float64) []detection {
	faces = slices.Clone(faces)
	slices.SortStableFunc(faces, func(a, b facedetection.Face) int { return cmp.Compare(b.Score, a.Score) })

	var ds []detection
	used := make([]bool, len(labels))
	for _, f := range faces {
		best, bestIoU, ignored := -1, minIoU, false
		for i, l := range labels {
			v := iou(f.Rect, l.rect)
			if l.ignore || !r.contains(l.rect) {
				ignored = ignored || v >= minIoU
			} else if !used[i] && v >= bestIoU {
				best, bestIoU = i, v
			}
		}
		if best >= 0 {
			used[best] = true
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

// curve calls f with the number of correct and wrong detections at each score,
// from the highest to the lowest.
func curve(ds []detection, f func(correct, wrong int)) {
	ds = slices.SortedFunc(slices.Values(ds), func(a, b detection) int { return cmp.Compare(b.score, a.score) })
	var correct, wrong int
	for i, d := range ds {
		if d.correct {
			correct++
		} else {
			wrong++
		}
		if i == len(ds)-1 || ds[i+1].score != d.score {
			f(correct, wrong)
		}
	}
}

// averagePrecision returns the area under the precision-recall curve, using the
// best precision at the same or a higher recall.
func averagePrecision(ds []detection, total int) float64 {
	var recall, precision []float64
	curve(ds, func(correct, wrong int) {
		recall = append(recall, float64(correct)/float64(total))
		precision = append(precision, float64(correct)/float64(correct+wrong))
	})
	var ap, best float64
	for i := len(recall) - 1; i >= 0; i-- {
		best = max(best, precision[i])
		previous := 0.0
		if i > 0 {
			previous = recall[i-1]
		}
		ap += (recall[i] - previous) * best
	}
	return ap
}

// recallAt returns the best recall with at most maxWrong wrong detections.
func recallAt(ds []detection, total, maxWrong int) float64 {
	var best int
	curve(ds, func(correct, wrong int) {
		if wrong <= maxWrong {
			best = correct
		}
	})
	return float64(best) / float64(total)
}
