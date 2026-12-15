# facedetection

Go bindings for [libfacedetection](https://github.com/ShiqiYu/libfacedetection).
The detector runs the embedded WebAssembly module with wazero. It needs no
cgo, native libraries, or separate model files.

```sh
go get github.com/xjasonlyu/facedetection
```

Given an `image.Image` named `img`, call `Detect` to process one image.

```go
faces, err := facedetection.Detect(img)
if err != nil {
    return err
}
for _, face := range faces {
    fmt.Printf("%v (%d%%) %v\n", face.Rect, face.Confidence, face.Landmarks)
}
```

Results are sorted by decreasing confidence. The rectangle and five landmarks
use the input image's coordinates, including for subimages. The landmarks are
the two eyes, nose, and two mouth corners, with each pair in left-to-right
order as seen by the viewer.

For a sequence of images, reuse a detector to keep its working memory between
frames. Calls on a single detector run one at a time.

```go
detector, err := facedetection.NewDetector()
if err != nil {
    return err
}
defer detector.Close()

for _, frame := range frames {
    faces, err := detector.Detect(frame)
    if err != nil {
        return err
    }
    fmt.Println(len(faces))
}
```
