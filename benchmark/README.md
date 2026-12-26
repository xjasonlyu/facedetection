# Benchmarks

These benchmarks measure speed, peak memory usage, and detection accuracy for three implementations:

- [YuNet](https://github.com/ShiqiYu/YuNet) runs as a native C++ shared library loaded with [purego](https://github.com/ebitengine/purego).
- [facedetection](../README.md) runs YuNet as WebAssembly with [wazero](https://wazero.io/).
- [pigo](https://github.com/esimov/pigo) is a pure Go face detector configured as shown in its README.

Both YuNet builds use the same upstream commit. The native build uses the unmodified sources. The Wasm build includes [kernels tuned for wazero](../lib/wazero_kernels.cpp) and uses [Go assembly](../internal/kernel) on some `amd64` CPUs, so the timing difference is only a rough estimate of WebAssembly overhead.

## Run

Run these commands from the `benchmark` directory on macOS or Linux. You need `make`, Go, Git, and a C++ compiler. The first run clones the sources of YuNet and Highway and builds the native shared library.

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

This checks that facedetection and native YuNet find the same faces in the three sample photos.

## Results

### Apple M5

Apple M5 (10 CPUs), darwin/arm64, go1.27.5

#### Speed

| Image | Threads | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 320x240 | 1 | 2.64 ms / 379 FPS | 3.26 ms / 307 FPS | 9.01 ms / 111 FPS |
| 640x480 | 1 | 9.90 ms / 101 FPS | 12.13 ms / 82 FPS | 46.11 ms / 22 FPS |
| 1920x1080 | 1 | 67.44 ms / 15 FPS | 82.61 ms / 12 FPS | 388.94 ms / 2.57 FPS |
| 320x240 | 10 | 2285 FPS | 1681 FPS | 700 FPS |
| 640x480 | 10 | 564 FPS | 439 FPS | 142 FPS |
| 1920x1080 | 10 | 82 FPS | 63 FPS | 17 FPS |

#### Peak memory

| Image | Threads | YuNet | facedetection | pigo | Baseline |
|---|---:|---:|---:|---:|---:|
| 320x240 | 1 | 17 MiB | 24 MiB | 13 MiB | 7 MiB |
| 640x480 | 1 | 43 MiB | 50 MiB | 14 MiB | 8 MiB |
| 1920x1080 | 1 | 245 MiB | 254 MiB | 35 MiB | 19 MiB |
| 320x240 | 10 | 100 MiB | 122 MiB | 22 MiB | 8 MiB |
| 640x480 | 10 | 344 MiB | 372 MiB | 28 MiB | 9 MiB |
| 1920x1080 | 10 | 2259 MiB | 2333 MiB | 95 MiB | 19 MiB |

#### Average precision at IoU 0.5

| Face height | Faces | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 79.7% | 79.7% | 31.8% |
| 50–99 px | 4595 | 89.8% | 89.8% | 43.6% |
| 100 px or more | 2734 | 93.7% | 93.7% | 50.6% |
| All | 19925 | 84.0% | 84.0% | 36.5% |

#### Average precision at IoU 0.3

| Face height | Faces | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 86.8% | 86.8% | 36.1% |
| 50–99 px | 4595 | 93.7% | 93.7% | 47.6% |
| 100 px or more | 2734 | 96.5% | 96.5% | 55.9% |
| All | 19925 | 89.7% | 89.7% | 40.6% |

#### Recall at 1 false positive per 10 images (IoU 0.5)

| Face height | Faces | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 20–49 px | 12596 | 63.6% | 63.6% | 26.0% |
| 50–99 px | 4595 | 86.0% | 86.0% | 40.2% |
| 100 px or more | 2734 | 92.1% | 92.1% | 50.1% |
| All | 19925 | 68.6% | 68.6% | 22.7% |

### AMD Ryzen 9 9950X

AMD Ryzen 9 9950X (2 CPUs), linux/amd64, go1.27.5

These results were measured in a KVM virtual machine, using only the 640x480 image. Average precision and recall are the same as on the Apple M5.

#### Speed

| Image | Threads | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 640x480 | 1 | 12.06 ms / 83 FPS | 18.18 ms / 55 FPS | 60.66 ms / 16 FPS |
| 640x480 | 2 | 145 FPS | 103 FPS | 32 FPS |

#### Peak memory

| Image | Threads | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 640x480 | 1 | 45 MiB | 49 MiB | 13 MiB |
| 640x480 | 2 | 79 MiB | 84 MiB | 15 MiB |

### Raspberry Pi 5

Raspberry Pi 5 (4 CPUs), linux/arm64, go1.27.5

Accuracy wasn't measured on this device.

#### Speed

| Image | Threads | YuNet | facedetection | pigo |
|---|---:|---:|---:|---:|
| 320x240 | 1 | 13.24 ms / 76 FPS | 17.75 ms / 56 FPS | 32.11 ms / 31 FPS |
| 640x480 | 1 | 49.96 ms / 20 FPS | 67.25 ms / 15 FPS | 163.10 ms / 6.13 FPS |
| 1920x1080 | 1 | 331.68 ms / 3.01 FPS | 487.11 ms / 2.05 FPS | 1396.89 ms / 0.72 FPS |
| 320x240 | 4 | 141 FPS | 112 FPS | 119 FPS |
| 640x480 | 4 | 38 FPS | 27 FPS | 24 FPS |
| 1920x1080 | 4 | 5 FPS | 3 FPS | 3 FPS |

#### Peak memory

| Image | Threads | YuNet | facedetection | pigo | Baseline |
|---|---:|---:|---:|---:|---:|
| 320x240 | 1 | 18 MiB | 22 MiB | 12 MiB | 7 MiB |
| 640x480 | 1 | 44 MiB | 48 MiB | 13 MiB | 8 MiB |
| 1920x1080 | 1 | 245 MiB | 252 MiB | 32 MiB | 18 MiB |
| 320x240 | 4 | 45 MiB | 52 MiB | 13 MiB | 7 MiB |
| 640x480 | 4 | 144 MiB | 152 MiB | 17 MiB | 8 MiB |
| 1920x1080 | 4 | 920 MiB | 943 MiB | 46 MiB | 18 MiB |

## How it works

### Speed and memory usage

The three [sample photos](../testdata) show 1, 8, and 31 people. The benchmark decodes each photo and warms up each detector before timing begins. Timings include pixel format conversion.

Each measurement runs in a separate process with one detector per thread. The tables show the median of five runs. Multithreaded results show the total FPS across all threads.

Peak memory is the maximum resident set size (RSS) of the entire process. The Baseline column shows the same measurement with no detector.

pigo's speed depends in part on the minimum face size, set to 20 pixels here.

### Accuracy

The WIDER FACE validation set contains 3226 images. YuNet was trained on a separate split of the same dataset, which may give it an advantage over pigo.

**Matching** is based on the intersection over union (IoU) of the predicted and labeled boxes, with a threshold of 0.5. The benchmark also reports average precision at IoU 0.3 to account for pigo's square bounding boxes.

**Height ranges** are evaluated separately. The benchmark ignores labels that are empty, marked as invalid, or less than 20 pixels tall.

- For a match, the height of the labeled face determines the range, even if the predicted box falls outside it.
- For an unmatched detection, the height of the predicted box determines the range. The detection counts as a false positive unless its IoU with an ignored or out-of-range label meets the threshold.

**Average precision (AP)** is the area under the interpolated precision–recall curve. It lets you compare detectors even when they use different confidence scales.

**Recall** is the share of labeled faces that are found. The recall table shows the highest recall each detector can achieve with at most 322 false positives across the 3226 images, or about 1 per 10. In the "All" row, all face sizes share that limit. This can make overall recall lower than recall in any individual range.

The official WIDER FACE evaluation groups faces into Easy, Medium, and Hard subsets, so the results are not directly comparable. Both YuNet builds discard detections with scores below 0.2, which can reduce recall and average precision.
