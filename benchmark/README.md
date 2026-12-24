# benchmark

This compares the speed, memory and accuracy of facedetection with two other libraries:

- [libfacedetection](https://github.com/ShiqiYu/libfacedetection) is the original C++ library, built from the same commit as the Wasm module but with the upstream kernels, and loaded with [purego](https://github.com/ebitengine/purego). Comparing the two shows roughly what running it as Wasm costs.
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
| 320x240, 1 thread | 2.67 ms / 374 FPS | 4.11 ms / 243 FPS | 9.01 ms / 111 FPS |
| 640x480, 1 thread | 9.96 ms / 100 FPS | 15.21 ms / 66 FPS | 46.13 ms / 22 FPS |
| 1920x1080, 1 thread | 68.30 ms / 15 FPS | 103.07 ms / 10 FPS | 389.63 ms / 3 FPS |
| 320x240, 10 threads | 2233 FPS | 1327 FPS | 703 FPS |
| 640x480, 10 threads | 557 FPS | 350 FPS | 140 FPS |
| 1920x1080, 10 threads | 82 FPS | 52 FPS | 17 FPS |

### Peak memory

| Image | libfacedetection | facedetection | pigo | baseline |
|---|---:|---:|---:|---:|
| 320x240, 1 thread | 17 MiB | 26 MiB | 14 MiB | 7 MiB |
| 640x480, 1 thread | 43 MiB | 51 MiB | 14 MiB | 8 MiB |
| 1920x1080, 1 thread | 245 MiB | 256 MiB | 35 MiB | 19 MiB |
| 320x240, 10 threads | 100 MiB | 126 MiB | 20 MiB | 8 MiB |
| 640x480, 10 threads | 344 MiB | 373 MiB | 29 MiB | 9 MiB |
| 1920x1080, 10 threads | 2257 MiB | 2335 MiB | 91 MiB | 19 MiB |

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

Each library detects the faces in the three photos in [testdata](../testdata), which show 1, 8 and 31 people. They are decoded in advance. The time includes converting the pixels to the format that the library needs.

Every measurement runs in its own process, with one detector per thread, and the tables show the median of five. The memory is the peak of the whole process, and the baseline is the same process without a detector.

The time pigo takes also depends on its parameters, such as the smallest face to look for, which is 20 pixels here.

### Accuracy

The validation set has 3226 photos with labeled faces. The model of libfacedetection was trained on the separate training set of WIDER FACE. It has not seen these photos, but it may still have an advantage over pigo.

A face counts as found if its box overlaps a label with an intersection over union (IoU) of at least 0.5. pigo returns square boxes, which fit the labels less well, so the results at 0.3 are included too. Labels that are empty, marked as invalid, or less than 20 pixels tall don't count.

Average precision combines how many faces are found and how many detections are wrong, over all score thresholds. This makes it possible to compare libraries whose scores have different scales. Each height range is evaluated on its own, ignoring detections outside it; in the recall table, every row uses the same budget of 1 false positive per 10 images across all 3226 photos, so the "All" row can have lower recall than the individual ranges because its false positives add up.

The results are not comparable with those published for WIDER FACE, which use other groups of faces. libfacedetection also leaves out faces with a score below 0.2, which lowers its average precision slightly.
