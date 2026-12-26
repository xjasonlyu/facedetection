# facedetection

[![CI](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml/badge.svg)](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/xjasonlyu/facedetection)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/xjasonlyu/facedetection.svg)](https://pkg.go.dev/github.com/xjasonlyu/facedetection)
[![License](https://img.shields.io/github/license/xjasonlyu/facedetection)](LICENSE)
[![Release](https://img.shields.io/github/v/release/xjasonlyu/facedetection)](https://github.com/xjasonlyu/facedetection/releases/latest)

Detect faces and facial landmarks in Go without cgo, shared libraries, or external model files.

The library embeds a WebAssembly build of [YuNet](https://github.com/ShiqiYu/YuNet) (formerly libfacedetection) and runs it with [wazero](https://wazero.io/).

| Single face | Group photo |
| :---: | :---: |
| <img src="docs/demo_single.jpg" alt="Single face and five facial landmarks detected" width="400"> | <img src="docs/demo_group.jpg" alt="Eight faces and facial landmarks detected in a group photo" width="400"> |

To draw faces and landmarks like this, clone this repository and run the [annotate example](examples/annotate/main.go). You can also use your own photo as the input.

```bash
go run ./examples/annotate testdata/astronaut.jpg output.jpg
```

## Install

Requires Go 1.25 or later.

```bash
go get github.com/xjasonlyu/facedetection
```

## Usage

[`facedetection.Detect`](https://pkg.go.dev/github.com/xjasonlyu/facedetection#Detect) takes an `image.Image` and returns faces in descending order of confidence. In the code below, `img` is the decoded [astronaut photo](testdata/astronaut.jpg). See [example_test.go](example_test.go) for runnable examples.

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
// Output:
// 0.94 (99,72)-(227,219) [(134,126) (192,129) (162,157) (134,179) (185,182)]
```

Each [`Face`](https://pkg.go.dev/github.com/xjasonlyu/facedetection#Face) has a confidence score, a bounding box, and five landmarks: the eyes, the tip of the nose, and the corners of the mouth. For each pair, the landmark on the subject's right comes first.

For multiple images, create a [`Detector`](https://pkg.go.dev/github.com/xjasonlyu/facedetection#Detector) to reuse memory between calls. Use one per goroutine and call `Close` when you're done. The package-level `Detect` function is safe to call concurrently.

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
	fmt.Println(len(faces)) // includes low-confidence detections
}
```

> [!TIP]
> `Detect` processes images at full resolution. Scale down large images first to reduce processing time and memory usage.

## Performance

On supported `amd64` and `arm64` systems, wazero compiles WebAssembly to native code. On other systems, it uses a slower interpreter.

| Metric | facedetection | YuNet (C++) | [pigo](https://github.com/esimov/pigo) (pure Go) |
|---|---:|---:|---:|
| 1 thread | 12.13 ms / 82 FPS | 9.90 ms / 101 FPS | 46.11 ms / 22 FPS |
| 10 threads | 439 FPS | 564 FPS | 142 FPS |
| Peak memory, 1 thread | 50 MiB | 43 MiB | 14 MiB |
| Average precision | 84.0% | 84.0% | 36.5% |

Speed and memory usage are measured using a 640×480 [group photo](testdata/astronaut_class_2013.jpg) on a 10-core Apple M5. Average precision is measured at IoU 0.5 on the [WIDER FACE](http://shuoyang1213.me/WIDERFACE/) validation set for faces at least 20 pixels tall. See [more results and how to reproduce them](benchmark/README.md).

On other devices, detecting faces in the same 640×480 photo with one thread takes:

| Device | facedetection | YuNet (C++) | pigo (pure Go) |
|---|---:|---:|---:|
| AMD Ryzen 9 9950X (`amd64`) | 18.18 ms / 55 FPS | 12.06 ms / 83 FPS | 60.66 ms / 16 FPS |
| Raspberry Pi 5 (`arm64`) | 67.25 ms / 15 FPS | 49.96 ms / 20 FPS | 163.10 ms / 6.13 FPS |

## Contributing

Issues and pull requests are welcome. Run `go test ./...` to test your changes.

The Wasm module is built from pinned revisions of YuNet and [Highway](https://github.com/google/highway), along with [kernels tuned for wazero](lib/wazero_kernels.cpp). If you change its sources, run `make -C lib` with the [Zig version used in CI](.github/workflows/ci.yml) and commit the updated binary. CI verifies that it matches the sources.

## License

Copyright © 2026 Jason Lyu

This software is distributed under the BSD 3-Clause license. See the [LICENSE](LICENSE) file for the full license text.

The embedded Wasm module includes third-party code under its own licenses. See [YuNet](lib/LICENSE.yunet) and [Highway](lib/LICENSE.highway).
