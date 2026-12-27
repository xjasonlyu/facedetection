# YuNet for Go

[![CI](https://github.com/xjasonlyu/yunet/actions/workflows/ci.yml/badge.svg)](https://github.com/xjasonlyu/yunet/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/xjasonlyu/yunet)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/xjasonlyu/yunet.svg)](https://pkg.go.dev/github.com/xjasonlyu/yunet)
[![License](https://img.shields.io/github/license/xjasonlyu/yunet)](LICENSE)
[![Release](https://img.shields.io/github/v/release/xjasonlyu/yunet)](https://github.com/xjasonlyu/yunet/releases/latest)

Detect faces and facial landmarks in Go without cgo, shared libraries, or external model files.

This library embeds a WebAssembly build of [YuNet](https://github.com/ShiqiYu/YuNet) (formerly libfacedetection) and runs it with [wazero](https://wazero.io/).

| Single face | Group photo |
| :---: | :---: |
| <img src="docs/demo_single.jpg" alt="Single face and five facial landmarks detected" width="400"> | <img src="docs/demo_group.jpg" alt="Eight faces and facial landmarks detected in a group photo" width="400"> |

Try the [annotate example](examples/annotate/main.go) with a sample photo or your own:

```bash
go run ./examples/annotate testdata/astronaut.jpg output.jpg
```

## Comparison

| | yunet | [GoCV](https://gocv.io/) (YuNet) | GoCV (Haar) | [pigo](https://github.com/esimov/pigo) |
|---|:---:|:---:|:---:|:---:|
| Neural network | ✅ | ✅ | ❌ | ❌ |
| No cgo or shared libraries | ✅ | ❌ | ❌ | ✅ |
| Embedded model | ✅ | ❌ | ❌ | ✅ |
| Facial landmarks | ✅ | ✅ | ❌ | ✅ |
| Faces found | 84.1% | 84.3% | 33.9% | 38.5% |
| Time per image | 12 ms | 8 ms | 41 ms | 46 ms |

"Faces found" is the share of labeled faces found in the [WIDER FACE](http://shuoyang1213.me/WIDERFACE/) validation set when each detector is allowed as many false positives as the Haar cascade, about 1.8 per image. It only counts faces at least 20 pixels tall. Times are for a 640×480 photo on one thread of an Apple M5.

GoCV 0.43 was tested separately and is not part of the [benchmark](benchmark/README.md).

## Install

Requires Go 1.25 or later.

```bash
go get github.com/xjasonlyu/yunet
```

## Usage

[`Detect`](https://pkg.go.dev/github.com/xjasonlyu/yunet#Detect) takes an `image.Image` and returns faces in descending order of confidence.

```go
faces, err := yunet.Detect(img) // testdata/astronaut.jpg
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

Each [`Face`](https://pkg.go.dev/github.com/xjasonlyu/yunet#Face) contains a confidence score, a bounding box, and five landmarks covering the eyes, nose, and mouth.

For multiple images, create a [`Detector`](https://pkg.go.dev/github.com/xjasonlyu/yunet#Detector) to reuse memory between calls. Use one per goroutine and call `Close` when you're done. The package-level `Detect` function is safe to call concurrently.

```go
d, err := yunet.New()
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
> `Detect` processes images at full resolution. A 12-megapixel photo takes over 1 GB of memory, so scale down large images first.

## Performance

On supported `amd64` and `arm64` systems, wazero compiles WebAssembly to native code. On other systems, it uses a slower interpreter.

| Metric | yunet | YuNet (C++) | [pigo](https://github.com/esimov/pigo) (pure Go) |
|---|---:|---:|---:|
| 1 thread | 12.13 ms / 82 FPS | 9.90 ms / 101 FPS | 46.11 ms / 22 FPS |
| 10 threads | 439 FPS | 564 FPS | 142 FPS |
| Peak memory, 1 thread | 50 MiB | 43 MiB | 14 MiB |
| Average precision | 84.0% | 84.0% | 36.5% |

Speed and memory usage are measured using a 640×480 [group photo](testdata/astronaut_class_2013.jpg) on a 10-core Apple M5. Average precision is measured at IoU 0.5 on the [WIDER FACE](http://shuoyang1213.me/WIDERFACE/) validation set for faces at least 20 pixels tall. See the [benchmark](benchmark/README.md) for more results and how to reproduce them.

Single-threaded performance on other devices using the same photo:

| Device | yunet | YuNet (C++) | pigo (pure Go) |
|---|---:|---:|---:|
| AMD Ryzen 9 9950X (`amd64`) | 18.18 ms / 55 FPS | 12.06 ms / 83 FPS | 60.66 ms / 16 FPS |
| Raspberry Pi 5 (`arm64`) | 67.25 ms / 15 FPS | 49.96 ms / 20 FPS | 163.10 ms / 6.13 FPS |

## Contributing

Issues and pull requests are welcome. Run `go test ./...` to test your changes.

If you change the [Wasm sources](lib/), run `make -C lib` with the Zig version used in [CI](.github/workflows/ci.yml) and commit the updated binary.

## License

Copyright © 2026 Jason Lyu

This software is distributed under the BSD 3-Clause license. See the [LICENSE](LICENSE) file for the full license text.

The embedded Wasm module includes third-party code under its own licenses. See upstream [YuNet](lib/LICENSE.yunet) and [Highway](lib/LICENSE.highway).
