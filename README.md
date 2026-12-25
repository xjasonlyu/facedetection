# facedetection

[![CI](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml/badge.svg)](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/xjasonlyu/facedetection)](go.mod)
[![Go Reference](https://pkg.go.dev/badge/github.com/xjasonlyu/facedetection.svg)](https://pkg.go.dev/github.com/xjasonlyu/facedetection)
[![License](https://img.shields.io/github/license/xjasonlyu/facedetection)](LICENSE)
[![Release](https://img.shields.io/github/v/release/xjasonlyu/facedetection)](https://github.com/xjasonlyu/facedetection/releases/latest)

A Go library for detecting faces and facial landmarks in images, without cgo or external files.

It embeds [YuNet](https://github.com/ShiqiYu/YuNet) (formerly libfacedetection) compiled to WebAssembly and runs it with [wazero](https://wazero.io/). It is as accurate as the original C++ library and takes only about 20% longer in our [benchmark](#performance).

| Single face | Group photo |
| :---: | :---: |
| <img src="docs/demo_single.jpg" alt="Single face and five facial landmarks detected" width="400"> | <img src="docs/demo_group.jpg" alt="Eight faces and facial landmarks detected in a group photo" width="400"> |

The photos are from NASA. See [testdata/README.md](testdata/README.md) for credits.

## Install

Requires Go 1.25 or later.

```bash
go get github.com/xjasonlyu/facedetection
```

## Usage

Use `Detect` to find the faces in an `image.Image`. Each face comes with a confidence score, a bounding box, and five facial landmarks.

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

For [astronaut.jpg](testdata/astronaut.jpg), this prints the following:

```text
0.94 (99,72)-(227,219) [(134,126) (192,129) (162,157) (134,179) (185,182)]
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

`Detect` does not scale the input image, and its time and memory grow with the number of pixels, so it is best to scale down large images first. A 12-megapixel photo can take over a gigabyte of memory. See the [API reference](https://pkg.go.dev/github.com/xjasonlyu/facedetection) for details.

## Performance

Detection is fast on amd64 and arm64, where wazero compiles Wasm to native code. On other architectures it falls back to an interpreter, so detection still works but is much slower.

This is how it compares with the original C++ library and [pigo](https://github.com/esimov/pigo), a face detector written in pure Go.

| | YuNet | facedetection | pigo |
|---|---:|---:|---:|
| 1 thread | 9.90 ms / 101 FPS | 12.13 ms / 82 FPS | 46.11 ms / 22 FPS |
| 10 threads | 564 FPS | 439 FPS | 142 FPS |
| Peak memory, 1 thread | 43 MiB | 50 MiB | 14 MiB |
| Average precision | 84.0% | 84.0% | 36.5% |

Speed and memory are measured on a 640x480 image on a 10-core Apple M5. Average precision is measured at IoU 0.5 on the validation set of [WIDER FACE](http://shuoyang1213.me/WIDERFACE/), for faces at least 20 pixels tall. See [benchmark/README.md](benchmark/README.md) for more results and how to run it yourself.

## Contributing

Issues and pull requests are welcome. Run `go test ./...` to test your changes.

`lib/yunet.wasm` is compiled from pinned upstream commits of YuNet and [Highway](https://github.com/google/highway), along with [kernels tuned for wazero](lib/wazero_kernels.cpp). To rebuild it, run `make -C lib` with Zig 0.17.1 and Git 2.49 or later. CI rebuilds the module and verifies that the committed binary matches its sources.

## License

Copyright © 2026 Jason Lyu

This software is distributed under the BSD 3-Clause license. See the [LICENSE](LICENSE) file for the full license text.

The embedded Wasm module includes third-party code under its own licenses. See [YuNet](lib/LICENSE.yunet) and [Highway](lib/LICENSE.highway).
