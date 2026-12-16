# benchmark

This compares the speed and memory of facedetection with two other libraries:

- [libfacedetection](https://github.com/ShiqiYu/libfacedetection) is the original C++ library, built from the same source as the Wasm module and called through cgo. The difference between the two is the cost of running it as Wasm.
- [pigo](https://github.com/esimov/pigo) is a face detector written in pure Go. It runs with the parameters from the example in its README.

## Run

You need Go, Git 2.49 or later, and a C++ compiler. The first run downloads the source of libfacedetection.

```bash
make run
```

Use `ARGS` to pass options, such as `make run ARGS="-rounds 10 -time 2s"`. `make test` checks that the libraries find the same faces.

## Results

Apple M5 (10 CPUs), darwin/arm64, go1.27.5

### Speed

| Image | libfacedetection | facedetection | pigo |
|---|---:|---:|---:|
| 640x480, 1 thread | 10.31 ms / 97 FPS | 32.80 ms / 30 FPS | 48.05 ms / 21 FPS |
| 320x240, 1 thread | 2.77 ms / 361 FPS | 8.92 ms / 112 FPS | 12.74 ms / 79 FPS |
| 160x120, 1 thread | 0.75 ms / 1334 FPS | 2.33 ms / 429 FPS | 3.63 ms / 275 FPS |
| 128x96, 1 thread | 0.44 ms / 2280 FPS | 1.41 ms / 708 FPS | 1.78 ms / 563 FPS |
| 640x480, 10 threads | 525 FPS | 172 FPS | 132 FPS |
| 320x240, 10 threads | 2064 FPS | 676 FPS | 471 FPS |
| 160x120, 10 threads | 8126 FPS | 2447 FPS | 1640 FPS |
| 128x96, 10 threads | 13598 FPS | 4306 FPS | 3351 FPS |

### Peak memory

| Image | libfacedetection | facedetection | pigo | baseline |
|---|---:|---:|---:|---:|
| 640x480, 1 thread | 53 MiB | 294 MiB | 33 MiB | 19 MiB |
| 320x240, 1 thread | 23 MiB | 75 MiB | 21 MiB | 13 MiB |
| 160x120, 1 thread | 15 MiB | 42 MiB | 16 MiB | 10 MiB |
| 128x96, 1 thread | 13 MiB | 32 MiB | 13 MiB | 9 MiB |
| 640x480, 10 threads | 353 MiB | 1424 MiB | 35 MiB | 20 MiB |
| 320x240, 10 threads | 106 MiB | 401 MiB | 24 MiB | 14 MiB |
| 160x120, 10 threads | 38 MiB | 157 MiB | 18 MiB | 11 MiB |
| 128x96, 10 threads | 28 MiB | 97 MiB | 18 MiB | 10 MiB |

## How it works

Each library detects the faces in [`group.jpg`](../testdata/group.jpg), scaled to each size in advance. The time includes converting the pixels to the format that the library needs.

Every measurement runs in its own process, with one detector per thread, and the tables show the median of five. The memory is the peak of the whole process, and the baseline is the same process without a detector.

Most of the peak memory of facedetection comes from growing the Wasm memory during the first detection. At 640x480, the Wasm memory itself ends up at 57 MiB.

The results don't say anything about accuracy. The time pigo takes also depends on its parameters, such as the smallest face to look for, which is 20 pixels here.
