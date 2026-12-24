# benchmark

This compares the speed, memory, and accuracy of facedetection with two other libraries:

- [libfacedetection](https://github.com/ShiqiYu/libfacedetection) is the original C++ library, built from the unmodified source of the same commit as the Wasm module and loaded with [purego](https://github.com/ebitengine/purego). The Wasm module also replaces some kernels with [versions tuned for wazero](../lib/wazero_kernels.cpp), so comparing the two shows roughly what running it as Wasm costs.
- [pigo](https://github.com/esimov/pigo) is a face detector written in pure Go. It runs with the parameters from the example in its README.

## Run

Run these commands from the `benchmark` directory on macOS or Linux. You need `make`, Go, Git 2.49 or later, and a C++ compiler. The first run clones the sources of libfacedetection and Highway and builds the native shared library.

```bash
make run
```

Use `ARGS` to pass flags (`-time`, `-rounds`, `-threads`), such as `make run ARGS="-rounds 10 -time 2s"`. `make test` checks that the libraries find the same faces.

```bash
make accuracy
```

This measures accuracy instead and requires `curl`. The first run downloads the validation set of [WIDER FACE](http://shuoyang1213.me/WIDERFACE/), which is about 366 MB. It is not part of this repository because of its license, CC BY-NC-ND 4.0.

## Results

Apple M5 (10 CPUs), darwin/arm64, go1.27.5

### Speed

| Image | libfacedetection | facedetection | pigo |
|---|---:|---:|---:|
| 320x240, 1 thread | 2.69 ms / 371 FPS | 3.35 ms / 298 FPS | 9.09 ms / 110 FPS |
| 640x480, 1 thread | 10.04 ms / 100 FPS | 12.42 ms / 81 FPS | 47.00 ms / 21 FPS |
| 1920x1080, 1 thread | 68.80 ms / 15 FPS | 85.58 ms / 12 FPS | 394.56 ms / 3 FPS |
| 320x240, 10 threads | 2074 FPS | 1511 FPS | 678 FPS |
| 640x480, 10 threads | 523 FPS | 402 FPS | 138 FPS |
| 1920x1080, 10 threads | 74 FPS | 57 FPS | 16 FPS |

### Peak memory

| Image | libfacedetection | facedetection | pigo | baseline |
|---|---:|---:|---:|---:|
| 320x240, 1 thread | 17 MiB | 24 MiB | 13 MiB | 7 MiB |
| 640x480, 1 thread | 43 MiB | 50 MiB | 14 MiB | 8 MiB |
| 1920x1080, 1 thread | 245 MiB | 254 MiB | 35 MiB | 19 MiB |
| 320x240, 10 threads | 100 MiB | 124 MiB | 21 MiB | 8 MiB |
| 640x480, 10 threads | 344 MiB | 372 MiB | 29 MiB | 9 MiB |
| 1920x1080, 10 threads | 2256 MiB | 2334 MiB | 95 MiB | 20 MiB |

### Average precision at IoU 0.5

| Face height | Faces | libfacedetection | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 79.7% | 79.7% | 31.8% |
| 50–99 px | 4595 | 89.8% | 89.8% | 43.6% |
| 100 px or more | 2734 | 93.7% | 93.7% | 50.6% |
| All | 19925 | 84.0% | 84.0% | 36.5% |

### Average precision at IoU 0.3

| Face height | Faces | libfacedetection | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 86.8% | 86.8% | 36.1% |
| 50–99 px | 4595 | 93.7% | 93.7% | 47.6% |
| 100 px or more | 2734 | 96.5% | 96.5% | 55.9% |
| All | 19925 | 89.7% | 89.7% | 40.6% |

### Recall at 1 false positive per 10 images (IoU 0.5)

| Face height | Faces | libfacedetection | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 63.6% | 63.6% | 26.0% |
| 50–99 px | 4595 | 86.0% | 86.0% | 40.2% |
| 100 px or more | 2734 | 92.1% | 92.1% | 50.1% |
| All | 19925 | 68.6% | 68.6% | 22.7% |

## How it works

### Speed and memory

Each library detects the faces in the three photos in [testdata](../testdata), which show 1, 8, and 31 people. They are decoded in advance. The time includes converting the pixels to the format that the library needs.

Every measurement runs in its own process, with one detector per thread, and the tables show the median of five. The memory is the peak of the whole process, and the baseline is the same process without a detector.

The time pigo takes also depends on its parameters, such as the smallest face to look for, which is 20 pixels here.

### Accuracy

The validation set has 3226 photos with labeled faces. The model of libfacedetection was trained on the separate training set of WIDER FACE. It has not seen these photos, but it may still have an advantage over pigo.

A face counts as found if its box overlaps a label with an intersection over union (IoU) of at least 0.5. pigo returns square boxes, which fit the labels less well, so the results at 0.3 are included too. Labels that are empty, marked as invalid, or less than 20 pixels tall don't count.

Average precision combines how many faces are found and how many detections are wrong, over all score thresholds. This makes it possible to compare libraries whose scores have different scales. Each height range is evaluated on its own, ignoring detections outside it; in the recall table, every row uses the same budget of 1 false positive per 10 images across all 3226 photos, so the "All" row can have lower recall than the individual ranges because its false positives add up.

The results are not comparable with those published for WIDER FACE, which use other groups of faces. libfacedetection also leaves out faces with a score below 0.2, which lowers its average precision slightly.
