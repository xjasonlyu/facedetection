package facedetection_test

import (
	"fmt"
	"image/jpeg"
	"log"
	"os"

	"github.com/xjasonlyu/facedetection"
)

func ExampleDetect() {
	f, err := os.Open("testdata/astronaut.jpg")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	img, err := jpeg.Decode(f)
	if err != nil {
		log.Fatal(err)
	}

	faces, err := facedetection.Detect(img)
	if err != nil {
		log.Fatal(err)
	}

	for _, face := range faces {
		if face.Score > 0.5 { // skip likely false positives
			fmt.Println(face.Score, face.Rect)
		}
	}
	// Output:
	// 0.94 (99,72)-(227,219)
}

func ExampleDetector() {
	d, err := facedetection.New()
	if err != nil {
		log.Fatal(err)
	}
	defer d.Close()

	for _, name := range []string{
		"testdata/astronaut.jpg",
		"testdata/astronaut_class_2013.jpg",
	} {
		f, err := os.Open(name)
		if err != nil {
			log.Fatal(err)
		}
		img, err := jpeg.Decode(f)
		f.Close()
		if err != nil {
			log.Fatal(err)
		}

		faces, err := d.Detect(img)
		if err != nil {
			log.Fatal(err)
		}

		var count int
		for _, face := range faces {
			if face.Score > 0.5 {
				count++
			}
		}
		fmt.Printf("%s: %d\n", name, count)
	}
	// Output:
	// testdata/astronaut.jpg: 1
	// testdata/astronaut_class_2013.jpg: 8
}
