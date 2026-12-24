# facedetection

[![CI](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml/badge.svg)](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/xjasonlyu/facedetection)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/xjasonlyu/facedetection.svg)](https://pkg.go.dev/github.com/xjasonlyu/facedetection)
[![License](https://img.shields.io/github/license/xjasonlyu/facedetection)](LICENSE)

A Go library for detecting faces and facial landmarks in images, with no cgo or external model files.

It embeds [libfacedetection](https://github.com/ShiqiYu/libfacedetection) compiled to WebAssembly and runs it with [wazero](https://wazero.io/).

<p>
  <img src="docs/astronaut.jpg" alt="Single face and five facial landmarks detected" width="49%">
  <img src="docs/astronaut_class_2013.jpg" alt="Eight faces and facial landmarks detected in a group photo" width="49%">
</p>

## Install

Requires Go 1.25 or later.

```bash
go get github.com/xjasonlyu/facedetection
```

## Usage

Use `Detect` to find the faces in an `image.Image`. Each face comes with a confidence score, a bounding box, and five facial landmarks (right eye, left eye, nose tip, right mouth corner, and left mouth corner, from the person's own perspective).

```go
faces, err := facedetection.Detect(img)
if err != nil {
	log.Fatal(err)
}
for _, face := range faces {
	if face.Score > 0.5 { // skip likely false positives
		fmt.Println(face.Score, face.Rect, face.Landmarks)
	}
}
```

To process multiple images, create a `Detector` and reuse it, then close it when done. A `Detector` is not safe for concurrent use, so each goroutine needs its own.

```go
d, err := facedetection.New()
if err != nil {
	log.Fatal(err)
}
defer d.Close()

for _, img := range images {
	faces, err := d.Detect(img)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(len(faces))
}
```

`Detect` does not scale the input image: time and memory grow with the number of pixels, so scale down large photos first. On 64-bit Unix and Windows, a `Detector`'s linear memory grows in place outside the Go heap (and does not count toward `GOMEMLIMIT` or heap profiles), so always call `Close` when done. See the [API reference](https://pkg.go.dev/github.com/xjasonlyu/facedetection) for details.

## Performance

Detection is fast on amd64 and arm64, where wazero compiles Wasm to native code. On other architectures it falls back to an interpreter, so detection still works but is much slower.

This is how it compares with the original C++ library and [pigo](https://github.com/esimov/pigo), a face detector written in pure Go.

| | libfacedetection | **facedetection** | pigo |
|---|---:|---:|---:|
| 1 thread | 10.01 ms / 100 FPS | 23.85 ms / 42 FPS | 46.22 ms / 22 FPS |
| 10 threads | 560 FPS | 240 FPS | 141 FPS |
| Peak memory, 1 thread | 43 MiB | 50 MiB | 14 MiB |
| Average precision | 84.0% | 84.0% | 36.5% |

Speed and memory are measured on a 640x480 image on a 10-core Apple M5. Average precision is measured at IoU 0.5 on the validation set of [WIDER FACE](http://shuoyang1213.me/WIDERFACE/), for faces at least 20 pixels tall. See [benchmark/README.md](benchmark/README.md) for more results and how to run it yourself.

## Building the Wasm module

`lib/libfacedetection.wasm` is compiled from pinned upstream commits of libfacedetection and [Highway](https://github.com/google/highway) with Zig (`make -C lib`). CI rebuilds the module and verifies that the committed binary matches its sources.

## License

Copyright © 2026 Jason Lyu

This software is distributed under the BSD 3-Clause license. See the [LICENSE](LICENSE) file for the full license text.

The embedded Wasm module includes third-party code under its own licenses. See [libfacedetection](lib/LICENSE.libfacedetection) and [Highway](lib/LICENSE.highway). The example images are derived from NASA photos; see [testdata/README.md](testdata/README.md) for attribution.
