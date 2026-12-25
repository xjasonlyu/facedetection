# facedetection

[![CI](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml/badge.svg)](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/xjasonlyu/facedetection)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/xjasonlyu/facedetection.svg)](https://pkg.go.dev/github.com/xjasonlyu/facedetection)
[![License](https://img.shields.io/github/license/xjasonlyu/facedetection)](LICENSE)
[![Release](https://img.shields.io/github/v/release/xjasonlyu/facedetection)](https://github.com/xjasonlyu/facedetection/releases/latest)

Detect faces in Go without cgo or external model files. Each detection includes a bounding box, a confidence score, and five facial landmarks.

The library embeds a WebAssembly build of [YuNet](https://github.com/ShiqiYu/YuNet) (formerly libfacedetection) and runs it with [wazero](https://wazero.io/).

| Single face | Group photo |
| :---: | :---: |
| <img src="docs/demo_single.jpg" alt="Single face and five facial landmarks detected" width="400"> | <img src="docs/demo_group.jpg" alt="Eight faces and facial landmarks detected in a group photo" width="400"> |

## Install

Requires Go 1.25 or later.

```bash
go get github.com/xjasonlyu/facedetection
```

## Usage

[`facedetection.Detect`](https://pkg.go.dev/github.com/xjasonlyu/facedetection#Detect) takes an `image.Image` and returns faces in descending order of confidence. In this example, `img` is the decoded [astronaut photo](testdata/astronaut.jpg). See [example_test.go](example_test.go) for runnable examples.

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

The five [landmarks](https://pkg.go.dev/github.com/xjasonlyu/facedetection#Face) are the eyes, the tip of the nose, and the corners of the mouth. For each pair, the subject's right side comes first.

To process multiple images, use a [`Detector`](https://pkg.go.dev/github.com/xjasonlyu/facedetection#Detector), which reuses memory between calls. Use one per goroutine and call `Close` when you're done. The package-level `Detect` function is safe to call concurrently.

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
> Scale down large images before calling `Detect`. It processes images at full resolution, so its time and memory grow with the number of pixels.

## Performance

On supported `amd64` and `arm64` systems, wazero compiles WebAssembly to native code. On other systems, it uses a slower interpreter.

| Metric | YuNet (C++) | facedetection | [pigo](https://github.com/esimov/pigo) (pure Go) |
|---|---:|---:|---:|
| 1 thread | 9.90 ms / 101 FPS | 12.13 ms / 82 FPS | 46.11 ms / 22 FPS |
| 10 threads | 564 FPS | 439 FPS | 142 FPS |
| Peak memory, 1 thread | 43 MiB | 50 MiB | 14 MiB |
| Average precision | 84.0% | 84.0% | 36.5% |

Speed and memory are measured on a 640x480 image on a 10-core Apple M5. Average precision is measured at IoU 0.5 on the [WIDER FACE](http://shuoyang1213.me/WIDERFACE/) validation set for faces at least 20 pixels tall. See [more results and how to reproduce them](benchmark/README.md).

## Contributing

Issues and pull requests are welcome. Run `go test ./...` to test your changes.

The Wasm module is built from pinned revisions of YuNet and [Highway](https://github.com/google/highway), along with [kernels tuned for wazero](lib/wazero_kernels.cpp). If you change its sources, run `make -C lib` with the [Zig version used in CI](.github/workflows/ci.yml) and commit the updated binary. CI verifies that it matches the sources.

## License

Copyright © 2026 Jason Lyu

This software is distributed under the BSD 3-Clause license. See the [LICENSE](LICENSE) file for the full license text.

The embedded Wasm module includes third-party code under its own licenses. See [YuNet](lib/LICENSE.yunet) and [Highway](lib/LICENSE.highway).

The example photos are from NASA. See [testdata/README.md](testdata/README.md) for credits.
