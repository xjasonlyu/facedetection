//go:build unix || windows

package facedetection

import (
	"strconv"
	"testing"
)

func TestDetectorMemoryDoesNotMove(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("the memory is copied as it grows on 32-bit platforms")
	}
	mem := newTestDetector(t).mod.Memory()
	before, _ := mem.Read(0, 1)
	if _, ok := mem.Grow(16); !ok {
		t.Fatal("cannot grow the memory")
	}
	after, _ := mem.Read(0, 1)
	if &before[0] != &after[0] {
		t.Error("the memory moved")
	}
}
