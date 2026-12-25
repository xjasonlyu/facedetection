# Benchmarks

These benchmarks measure speed, peak memory usage, and detection accuracy for three implementations:

- [YuNet](https://github.com/ShiqiYu/YuNet) runs as a native C++ shared library loaded with [purego](https://github.com/ebitengine/purego).
- [facedetection](../README.md) runs YuNet as WebAssembly with [wazero](https://wazero.io/).
- [pigo](https://github.com/esimov/pigo) is a pure Go face detector configured as shown in its README.

Both YuNet builds use the same upstream commit. The native build uses the unmodified sources. The Wasm build includes [kernels tuned for wazero](../lib/wazero_kernels.cpp), so the timing difference is only a rough estimate of WebAssembly overhead.

## Run

Run these commands from the `benchmark` directory on macOS or Linux. You need `make`, Go, Git 2.49 or later, and a C++ compiler. The first run clones the sources of YuNet and Highway and builds the native shared library.

### Speed and memory usage

```bash
make run
```

Use `ARGS` to set the `-time`, `-rounds`, or `-threads` flags, for example `make run ARGS="-rounds 10 -time 2s"`.

### Accuracy

```bash
make accuracy
```

The first run uses `curl` to download the [WIDER FACE](http://shuoyang1213.me/WIDERFACE/) validation set, which is about 366 MB. It is not part of this repository because of its license, CC BY-NC-ND 4.0.

### Tests

```bash
make test
```

This checks that facedetection and native YuNet find the same faces in the three sample images.

## Results

Apple M5 (10 CPUs), darwin/arm64, go1.27.5

### Speed

| Image | Threads | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 320x240 | 1 | 2.64 ms / 379 FPS | 3.26 ms / 307 FPS | 9.01 ms / 111 FPS |
| 640x480 | 1 | 9.90 ms / 101 FPS | 12.13 ms / 82 FPS | 46.11 ms / 22 FPS |
| 1920x1080 | 1 | 67.44 ms / 15 FPS | 82.61 ms / 12 FPS | 388.94 ms / 3 FPS |
| 320x240 | 10 | 2285 FPS | 1681 FPS | 700 FPS |
| 640x480 | 10 | 564 FPS | 439 FPS | 142 FPS |
| 1920x1080 | 10 | 82 FPS | 63 FPS | 17 FPS |

### Peak memory

| Image | Threads | YuNet | facedetection | pigo | Baseline |
|---|---:|---:|---:|---:|---:|
| 320x240 | 1 | 17 MiB | 24 MiB | 13 MiB | 7 MiB |
| 640x480 | 1 | 43 MiB | 50 MiB | 14 MiB | 8 MiB |
| 1920x1080 | 1 | 245 MiB | 254 MiB | 35 MiB | 19 MiB |
| 320x240 | 10 | 100 MiB | 122 MiB | 22 MiB | 8 MiB |
| 640x480 | 10 | 344 MiB | 372 MiB | 28 MiB | 9 MiB |
| 1920x1080 | 10 | 2259 MiB | 2333 MiB | 95 MiB | 19 MiB |

### Average precision at IoU 0.5

| Face height | Faces | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 79.7% | 79.7% | 31.8% |
| 50–99 px | 4595 | 89.8% | 89.8% | 43.6% |
| 100 px or more | 2734 | 93.7% | 93.7% | 50.6% |
| All | 19925 | 84.0% | 84.0% | 36.5% |

### Average precision at IoU 0.3

| Face height | Faces | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 86.8% | 86.8% | 36.1% |
| 50–99 px | 4595 | 93.7% | 93.7% | 47.6% |
| 100 px or more | 2734 | 96.5% | 96.5% | 55.9% |
| All | 19925 | 89.7% | 89.7% | 40.6% |

### Recall at 1 false positive per 10 images (IoU 0.5)

| Face height | Faces | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 63.6% | 63.6% | 26.0% |
| 50–99 px | 4595 | 86.0% | 86.0% | 40.2% |
| 100 px or more | 2734 | 92.1% | 92.1% | 50.1% |
| All | 19925 | 68.6% | 68.6% | 22.7% |

## How it works

### Speed and memory usage

Each library processes three photos from [testdata](../testdata), which show 1, 8, and 31 people. The benchmark decodes each photo and warms up each detector before timing begins. Timings include converting the pixels to the format that each library needs.

Each measurement runs in a separate process with one detector per thread. The tables show the median of five runs. Multithreaded results show the total FPS across all threads.

Peak memory is the maximum resident set size (RSS) of the entire process. The Baseline column shows the same measurement with no detector.

pigo's speed depends in part on the minimum face size, set to 20 pixels here.

### Accuracy

The WIDER FACE validation set has 3226 photos with labeled faces. The YuNet model was trained on the separate training set, so it has not seen these photos, but it may still have an advantage over pigo.

**Matching** is based on the intersection over union (IoU) of the predicted and labeled boxes, with a threshold of 0.5. Because pigo returns square boxes, which fit the labels less well, results at a threshold of 0.3 are also included.

**Height ranges** are evaluated separately. The benchmark ignores labels that are empty, marked as invalid, or less than 20 pixels tall.

- For a match, the height of the labeled face determines the range, even if the predicted box falls outside it.
- For an unmatched detection, the height of the predicted box determines the range. The detection counts as a false positive unless its IoU with an ignored or out-of-range label meets the threshold.

**Average precision (AP)** is the area under the interpolated precision–recall curve. This allows detectors to be compared even if their confidence scores use different scales.

**Recall** is the share of labeled faces that are found. The recall table shows the highest recall each detector can achieve with at most 322 false positives across the 3226 photos, or about 1 per 10 images. In the "All" row, all face sizes share that limit. This can make overall recall lower than recall in any individual range.

These results are not directly comparable to published WIDER FACE results, which use the Easy, Medium, and Hard subsets. Both YuNet builds discard detections with scores below 0.2, which can reduce recall and average precision.
