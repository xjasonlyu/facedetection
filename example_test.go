package yunet_test

import (
	"fmt"
	"image/jpeg"
	"log"
	"os"

	"github.com/xjasonlyu/yunet"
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

	faces, err := yunet.Detect(img)
	if err != nil {
		log.Fatal(err)
	}

	for _, face := range faces {
		if face.Score > 0.5 { // skip likely false positives
			fmt.Printf("score=%.2f rect=%v nose=%v\n", face.Score, face.Rect, face.Landmarks.NoseTip)
		}
	}
	// Output:
	// score=0.94 rect=(99,72)-(227,219) nose=(162,157)
}

func ExampleDetector() {
	d, err := yunet.New()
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
