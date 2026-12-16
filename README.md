# facedetection

[![CI](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml/badge.svg)](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/xjasonlyu/facedetection.svg)](https://pkg.go.dev/github.com/xjasonlyu/facedetection)
[![License](https://img.shields.io/github/license/xjasonlyu/facedetection)](LICENSE)

A Go library for detecting faces and facial landmarks in images.

Based on [libfacedetection](https://github.com/ShiqiYu/libfacedetection) compiled to [Wasm](https://webassembly.org/) and used with [wazero](https://wazero.io/) runtime (cgo-free).

## Install

```bash
go get -u github.com/xjasonlyu/facedetection
```

## Build tags

On platforms that wazero has no compiler for, such as `386`, `riscv64`, and iOS, the library uses Go code generated from the Wasm module by [wasm2go](https://github.com/ncruces/wasm2go) instead, because the wazero interpreter is much slower.

* `wasm2go` - use the generated code on all platforms

The results are the same, but detection is slower than with the wazero compiler.

## API

Use `Detect` to find the faces in an image. Each face comes with a confidence score, a bounding box, and five facial landmarks.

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

## Author

- Jason Lyu ([@xjasonlyu](https://github.com/xjasonlyu))

## License

Copyright © 2026 Jason Lyu

This software is distributed under the BSD 3-Clause license. See the [LICENSE](LICENSE) file for the full license text.

The embedded Wasm module and the Go code generated from it include third-party code under its own licenses. See [libfacedetection](lib/LICENSE.libfacedetection) and [Highway](lib/LICENSE.highway).
