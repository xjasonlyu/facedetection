// Command benchmark compares the speed and memory of facedetection with
// libfacedetection and pigo, and prints the results as Markdown.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"log"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	duration = flag.Duration("time", time.Second, "duration of each measurement")
	rounds   = flag.Int("rounds", 5, "measurements per table cell, of which the median is shown")
	threads  = flag.Int("threads", runtime.NumCPU(), "threads in the multi-threaded measurements")
	child    = flag.String("child", "", "measure one `case` and print it as JSON (for internal use)")
)

var images = []struct{ file, size string }{
	{"astronaut.jpg", "320x240"},
	{"astronaut_class_2013.jpg", "640x480"},
	{"astronaut_class_1998.jpg", "1920x1080"},
}

// A benchCase is one cell of the tables.
type benchCase struct {
	Library string
	Image   string // file name
	Threads int
}

type result struct {
	FPS    float64 // images per second over all threads
	Memory float64 // peak resident memory of the process in MiB
}

func main() {
	log.SetFlags(0)
	flag.Parse()

	if *child != "" {
		var c benchCase
		if err := json.Unmarshal([]byte(*child), &c); err != nil {
			log.Fatal(err)
		}
		r, err := measure(c)
		if err != nil {
			log.Fatal(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
			log.Fatal(err)
		}
		return
	}

	if *rounds < 1 || *threads < 1 {
		log.Fatal("-rounds and -threads must be at least 1")
	}
	results := make(map[benchCase][]result)
	// Finish a round before starting the next one, so that a slowdown of the
	// machine does not affect only one library.
	for i := range *rounds {
		for _, c := range cases() {
			fmt.Fprintf(os.Stderr, "\r\033[Kround %d/%d: %s %s", i+1, *rounds, c.Library, c.Image)
			r, err := spawn(c)
			if err != nil {
				log.Fatalf("\n%+v: %v", c, err)
			}
			results[c] = append(results[c], r)
		}
	}
	fmt.Fprint(os.Stderr, "\r\033[K")
	printTables(results)
}

func cases() []benchCase {
	var cs []benchCase
	for _, img := range images {
		for _, n := range threadCounts() {
			for _, l := range libraries {
				cs = append(cs, benchCase{l.name, img.file, n})
			}
		}
	}
	return cs
}

func threadCounts() []int { return slices.Compact([]int{1, *threads}) }

// spawn measures c in a new process, because the peak memory of a process never
// goes down.
func spawn(c benchCase) (r result, err error) {
	exe, err := os.Executable()
	if err != nil {
		return r, err
	}
	arg, err := json.Marshal(c)
	if err != nil {
		return r, err
	}
	cmd := exec.Command(exe, "-child", string(arg), "-time", duration.String())
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(out, &r)
}

func measure(c benchCase) (result, error) {
	i := slices.IndexFunc(libraries, func(l library) bool { return l.name == c.Library })
	if i < 0 {
		return result{}, fmt.Errorf("unknown library %q", c.Library)
	}
	img, err := loadImage(c.Image)
	if err != nil {
		return result{}, err
	}

	var ready, done sync.WaitGroup
	start := make(chan struct{})
	rates := make([]float64, c.Threads)
	errs := make([]error, c.Threads)
	ready.Add(c.Threads)
	for t := range c.Threads {
		done.Go(func() {
			runtime.LockOSThread()
			d, err := libraries[i].new()
			if err == nil {
				_, err = d.Detect(img) // warm up
			}
			ready.Done()
			<-start

			n, begin := 0, time.Now()
			for err == nil && time.Since(begin) < *duration {
				_, err = d.Detect(img)
				n++
			}
			rates[t] = float64(n) / time.Since(begin).Seconds()
			errs[t] = err
		})
	}
	ready.Wait()
	close(start)
	done.Wait()

	var r result
	for t := range c.Threads {
		if errs[t] != nil {
			return r, errs[t]
		}
		r.FPS += rates[t]
	}
	r.Memory, err = peakMemory()
	return r, err
}

// loadImage returns the named image from testdata.
func loadImage(name string) (*image.RGBA, error) {
	f, err := os.Open("../testdata/" + name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := jpeg.Decode(f)
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Rect, src, dst.Rect.Min, draw.Src)
	return dst, nil
}

// peakMemory returns the peak resident memory of this process in MiB.
func peakMemory() (float64, error) {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		return 0, err
	}
	if runtime.GOOS == "darwin" {
		return float64(u.Maxrss) / (1 << 20), nil // in bytes
	}
	return float64(u.Maxrss) / (1 << 10), nil // in KiB
}

func printTables(results map[benchCase][]result) {
	fmt.Printf("%s (%d CPUs), %s/%s, %s\n\n",
		cpuName(), runtime.NumCPU(), runtime.GOOS, runtime.GOARCH, runtime.Version())

	fmt.Println("### Speed")
	printTable(func(c benchCase) string {
		if c.Library == baseline {
			return ""
		}
		fps := median(results[c], func(r result) float64 { return r.FPS })
		if c.Threads > 1 {
			return fmt.Sprintf("%.0f FPS", fps)
		}
		return fmt.Sprintf("%.2f ms / %.0f FPS", 1000/fps, fps)
	})

	fmt.Println("\n### Peak memory")
	printTable(func(c benchCase) string {
		return fmt.Sprintf("%.0f MiB", median(results[c], func(r result) float64 { return r.Memory }))
	})
}

// printTable prints a table with the given cells. It leaves out the libraries
// whose cells are empty.
func printTable(cell func(benchCase) string) {
	var header, rule strings.Builder
	header.WriteString("\n| Image |")
	rule.WriteString("|---|")
	var names []string
	for _, l := range libraries {
		if cell(benchCase{l.name, images[0].file, 1}) != "" {
			names = append(names, l.name)
			header.WriteString(" " + l.name + " |")
			rule.WriteString("---:|")
		}
	}
	fmt.Println(header.String())
	fmt.Println(rule.String())
	for _, n := range threadCounts() {
		for _, img := range images {
			if n == 1 {
				fmt.Printf("| %s, 1 thread |", img.size)
			} else {
				fmt.Printf("| %s, %d threads |", img.size, n)
			}
			for _, name := range names {
				fmt.Printf(" %s |", cell(benchCase{name, img.file, n}))
			}
			fmt.Println()
		}
	}
}

func median(rs []result, value func(result) float64) float64 {
	vs := make([]float64, len(rs))
	for i, r := range rs {
		vs[i] = value(r)
	}
	slices.Sort(vs)
	n := len(vs)
	return (vs[(n-1)/2] + vs[n/2]) / 2
}

func cpuName() string {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("sysctl", "-n", "machdep.cpu.brand_string").Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	info, _ := os.ReadFile("/proc/cpuinfo")
	for line := range strings.Lines(string(info)) {
		if key, value, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(key) == "model name" {
			return strings.TrimSpace(value)
		}
	}
	return "Unknown CPU"
}
