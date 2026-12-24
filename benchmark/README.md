# benchmark

This compares the speed and memory of facedetection with two other libraries:

- [libfacedetection](https://github.com/ShiqiYu/libfacedetection) is the original C++ library, built from the same source as the Wasm module and loaded with [purego](https://github.com/ebitengine/purego). Comparing the two shows roughly what running it as Wasm costs.
- [pigo](https://github.com/esimov/pigo) is a face detector written in pure Go. It runs with the parameters from the example in its README.

## Run

You need macOS or Linux, with Go, Git 2.49 or later, and a C++ compiler. The first run downloads the source of libfacedetection.

```bash
make run
```

Use `ARGS` to pass options, such as `make run ARGS="-rounds 10 -time 2s"`. `make test` checks that the libraries find the same faces.

## Results

Apple M5 (10 CPUs), darwin/arm64, go1.27.5

### Speed

| Image | libfacedetection | facedetection | pigo |
|---|---:|---:|---:|
| 320x240, 1 thread | 2.64 ms / 378 FPS | 6.40 ms / 156 FPS | 9.03 ms / 111 FPS |
| 640x480, 1 thread | 10.01 ms / 100 FPS | 23.85 ms / 42 FPS | 46.22 ms / 22 FPS |
| 1920x1080, 1 thread | 67.86 ms / 15 FPS | 164.62 ms / 6 FPS | 390.70 ms / 3 FPS |
| 320x240, 10 threads | 2240 FPS | 891 FPS | 700 FPS |
| 640x480, 10 threads | 560 FPS | 240 FPS | 141 FPS |
| 1920x1080, 10 threads | 80 FPS | 35 FPS | 17 FPS |

### Peak memory

| Image | libfacedetection | facedetection | pigo | baseline |
|---|---:|---:|---:|---:|
| 320x240, 1 thread | 17 MiB | 24 MiB | 14 MiB | 7 MiB |
| 640x480, 1 thread | 43 MiB | 50 MiB | 14 MiB | 8 MiB |
| 1920x1080, 1 thread | 245 MiB | 254 MiB | 34 MiB | 18 MiB |
| 320x240, 10 threads | 100 MiB | 123 MiB | 20 MiB | 8 MiB |
| 640x480, 10 threads | 344 MiB | 372 MiB | 28 MiB | 9 MiB |
| 1920x1080, 10 threads | 2257 MiB | 2334 MiB | 94 MiB | 19 MiB |

## How it works

Each library detects the faces in the three photos in [testdata](../testdata), which show 1, 8 and 31 people. They are decoded in advance. The time includes converting the pixels to the format that the library needs.

Every measurement runs in its own process, with one detector per thread, and the tables show the median of five. The memory is the peak of the whole process, and the baseline is the same process without a detector.

The results don't say anything about accuracy. The time pigo takes also depends on its parameters, such as the smallest face to look for, which is 20 pixels here.
