# facedetection

[![CI](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml/badge.svg)](https://github.com/xjasonlyu/facedetection/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/xjasonlyu/facedetection.svg)](https://pkg.go.dev/github.com/xjasonlyu/facedetection)
[![License](https://img.shields.io/github/license/xjasonlyu/facedetection)](LICENSE)

Go library for detecting faces and facial landmarks in images.

Based on [libfacedetection](https://github.com/ShiqiYu/libfacedetection) compiled to [Wasm](https://webassembly.org/) and used with the [wazero](https://wazero.io/) runtime (cgo-free).

## Install

```bash
go get github.com/xjasonlyu/facedetection
```

## Usage

```go
// img is any image.Image, such as one returned by image.Decode.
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

To process many images, create a `Detector` with `New` and reuse it. Scale down large images first, as time and memory grow with the number of pixels.

## Author

- Jason Lyu ([@xjasonlyu](https://github.com/xjasonlyu))

## License

Copyright © 2026 Jason Lyu

This software is distributed under the BSD 3-Clause license. See the [LICENSE](LICENSE) file for the full license text.

The embedded Wasm module includes third-party code under its own licenses. See [libfacedetection](lib/LICENSE.libfacedetection) and [Highway](lib/LICENSE.highway).
