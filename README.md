# facedetection

A Go package that detects faces in images, with a confidence score, a bounding box and five landmarks for each face.

It runs [libfacedetection](https://github.com/ShiqiYu/libfacedetection), compiled to WebAssembly and embedded in the package, on [wazero](https://github.com/tetratelabs/wazero). There is no cgo, and there are no shared libraries or model files to install.

## Install

```sh
go get github.com/xjasonlyu/facedetection
```

## Example

```go
package main

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"os"

	"github.com/xjasonlyu/facedetection"
)

func main() {
	f, err := os.Open("photo.jpg")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		log.Fatal(err)
	}

	faces, err := facedetection.Detect(img)
	if err != nil {
		log.Fatal(err)
	}
	for _, face := range faces {
		if face.Score < 0.5 {
			continue // results are not filtered by score
		}
		fmt.Println(face.Score, face.Rect, face.Landmarks)
	}
}
```

Images are not scaled down either. Large ones are slow and take a lot of memory (about 2 GB at 12 megapixels), so scale them down first.
