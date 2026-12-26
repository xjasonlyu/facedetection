// Command benchmark compares the speed, memory, and accuracy of face detection
// libraries.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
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
	flagTime     = flag.Duration("time", time.Second, "duration of each measurement")
	flagRounds   = flag.Int("rounds", 5, "measurements per table cell, of which the median is shown")
	flagThreads  = flag.Int("threads", runtime.NumCPU(), "threads in the multi-threaded and accuracy runs")
	flagAccuracy = flag.Bool("accuracy", false, "measure the accuracy instead of the speed and memory")
	flagChild    = flag.String("child", "", "measure one `case` and print it as JSON (for internal use)")
)

var images = []struct{ file, size string }{
	{"astronaut.jpg", "320x240"},
	{"astronaut_class_2013.jpg", "640x480"},
	{"astronaut_class_1998.jpg", "1920x1080"},
}

type benchCase struct {
	Library string
	Image   string
	Threads int
}

type result struct {
	FPS    float64 // images per second over all threads
	Memory float64 // peak resident memory of the process in MiB
}

func main() {
	log.SetFlags(0)
	flag.Parse()

	if *flagChild != "" {
		var c benchCase
		if err := json.Unmarshal([]byte(*flagChild), &c); err != nil {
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

	if *flagTime <= 0 {
		log.Fatal("-time must be positive")
	}
	if *flagRounds < 1 || *flagThreads < 1 {
		log.Fatal("-rounds and -threads must be at least 1")
	}
	if *flagAccuracy {
		if err := runAccuracy(); err != nil {
			log.Fatal(err)
		}
		return
	}

	results := make(map[benchCase][]result)
	// Alternate between the libraries, so that a slowdown affects all of them.
	for i := range *flagRounds {
		for _, c := range cases() {
			fmt.Fprintf(os.Stderr, "\r\033[Kround %d/%d: %s %s", i+1, *flagRounds, c.Library, c.Image)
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
			for _, lib := range libraries {
				cs = append(cs, benchCase{lib.name, img.file, n})
			}
		}
	}
	return cs
}

func threadCounts() []int { return slices.Compact([]int{1, *flagThreads}) }

// spawn measures c in a new process, because peak memory never goes down.
func spawn(c benchCase) (result, error) {
	exe, err := os.Executable()
	if err != nil {
		return result{}, err
	}
	arg, err := json.Marshal(c)
	if err != nil {
		return result{}, err
	}
	cmd := exec.Command(exe, "-child", string(arg), "-time", flagTime.String())
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return result{}, err
	}
	var r result
	err = json.Unmarshal(out, &r)
	return r, err
}

func measure(c benchCase) (result, error) {
	idx := slices.IndexFunc(libraries, func(lib library) bool { return lib.name == c.Library })
	if idx < 0 {
		return result{}, fmt.Errorf("unknown library %q", c.Library)
	}
	lib := libraries[idx]
	img, err := loadImage(c.Image)
	if err != nil {
		return result{}, err
	}

	var ready, done sync.WaitGroup
	start := make(chan struct{})
	rates := make([]float64, c.Threads)
	errs := make([]error, c.Threads)
	ready.Add(c.Threads)
	for i := range c.Threads {
		done.Go(func() {
			// Intentionally not unlocked so that the OS thread carrying C++ TLS
			// is terminated when the goroutine exits.
			runtime.LockOSThread()
			d, err := lib.new()
			if err == nil {
				defer d.Close()
				_, err = d.Detect(img) // warm up
			}
			ready.Done()
			<-start

			n, t0 := 0, time.Now()
			for err == nil && time.Since(t0) < *flagTime {
				_, err = d.Detect(img)
				n++
			}
			rates[i] = float64(n) / time.Since(t0).Seconds()
			errs[i] = err
		})
	}
	ready.Wait()
	close(start)
	done.Wait()

	var r result
	for i := range c.Threads {
		if errs[i] != nil {
			return r, errs[i]
		}
		r.FPS += rates[i]
	}
	r.Memory, err = peakMemory()
	return r, err
}

func loadImage(name string) (*image.RGBA, error) {
	f, err := os.Open("../testdata/" + name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return decodeImage(f)
}

func decodeImage(r io.Reader) (*image.RGBA, error) {
	src, err := jpeg.Decode(r)
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Rect, src, dst.Rect.Min, draw.Src)
	return dst, nil
}

// peakMemory returns the peak resident memory in MiB.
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

	fmt.Println("#### Speed")
	printTable(func(c benchCase) string {
		if c.Library == baseline {
			return ""
		}
		fps := median(results[c], func(r result) float64 { return r.FPS })
		if c.Threads > 1 {
			return formatFPS(fps)
		}
		return fmt.Sprintf("%.2f ms / %s", 1000/fps, formatFPS(fps))
	})

	fmt.Println("\n#### Peak memory")
	printTable(func(c benchCase) string {
		return fmt.Sprintf("%.0f MiB", median(results[c], func(r result) float64 { return r.Memory }))
	})
}

func formatFPS(fps float64) string {
	if fps < 10 {
		return fmt.Sprintf("%.2f FPS", fps)
	}
	return fmt.Sprintf("%.0f FPS", fps)
}

// printTable leaves out libraries whose cells are empty.
func printTable(cell func(benchCase) string) {
	var header, rule strings.Builder
	header.WriteString("\n| Image | Threads |")
	rule.WriteString("|---|---:|")
	var names []string
	for _, lib := range libraries {
		if cell(benchCase{lib.name, images[0].file, 1}) != "" {
			names = append(names, lib.name)
			header.WriteString(" " + lib.name + " |")
			rule.WriteString("---:|")
		}
	}
	fmt.Println(header.String())
	fmt.Println(rule.String())
	for _, n := range threadCounts() {
		for _, img := range images {
			fmt.Printf("| %s | %d |", img.size, n)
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
