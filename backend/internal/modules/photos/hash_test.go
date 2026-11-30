package photos

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func encodeTestPNG(w, h int, fn func(x, y int) color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, fn(x, y))
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestComputePerceptualDHashSimilarity(t *testing.T) {
	imgA := encodeTestPNG(64, 64, func(x, y int) color.RGBA {
		return color.RGBA{R: uint8(x * 3), G: uint8(y * 3), B: 120, A: 255}
	})
	// Slightly brighter version of the same gradient should yield identical or very close dHash.
	imgB := encodeTestPNG(64, 64, func(x, y int) color.RGBA {
		return color.RGBA{R: uint8(x*3 + 10), G: uint8(y*3 + 10), B: 130, A: 255}
	})
	// Inverted gradient should have a large Hamming distance.
	imgC := encodeTestPNG(64, 64, func(x, y int) color.RGBA {
		return color.RGBA{R: uint8(255 - x*3), G: uint8(255 - y*3), B: 40, A: 255}
	})

	hA, err := ComputePerceptualDHash(imgA)
	if err != nil {
		t.Fatalf("hash A failed: %v", err)
	}
	hB, err := ComputePerceptualDHash(imgB)
	if err != nil {
		t.Fatalf("hash B failed: %v", err)
	}
	hC, err := ComputePerceptualDHash(imgC)
	if err != nil {
		t.Fatalf("hash C failed: %v", err)
	}

	if distAB := HammingDistance(hA, hB); distAB > 4 {
		t.Fatalf("expected similar images to have small hamming distance, got %d", distAB)
	}
	if distAC := HammingDistance(hA, hC); distAC < 20 {
		t.Fatalf("expected inverted images to have large hamming distance, got %d", distAC)
	}
}
