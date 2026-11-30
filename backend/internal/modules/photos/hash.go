package photos

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math/bits"

	_ "golang.org/x/image/webp"
)

// ComputeSHA256Hex computes the lowercase hex SHA-256 digest of raw bytes.
func ComputeSHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ComputePerceptualDHash computes a 64-bit difference hash (dHash) from image bytes.
// Supports JPEG, PNG, GIF, and WebP without CGO dependencies.
func ComputePerceptualDHash(data []byte) (int64, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return 0, fmt.Errorf("decode image for perceptual hash: %w", err)
	}

	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w < 9 || h < 8 {
		return 0, fmt.Errorf("image dimensions too small for dHash: %dx%d", w, h)
	}

	// Sample a 9x8 grayscale grid using bilinear/nearest-center coordinates.
	const gridW, gridH = 9, 8
	var lum [gridH][gridW]uint32

	for y := 0; y < gridH; y++ {
		srcY := bounds.Min.Y + (y*h)/gridH
		for x := 0; x < gridW; x++ {
			srcX := bounds.Min.X + (x*w)/gridW
			r, g, b, _ := img.At(srcX, srcY).RGBA()
			// ITU-R BT.601 luma in 16-bit integer space.
			lum[y][x] = (299*r + 587*g + 114*b) / 1000
		}
	}

	var hash uint64
	var bitIdx uint
	for y := 0; y < gridH; y++ {
		for x := 0; x < gridW-1; x++ {
			if lum[y][x] > lum[y][x+1] {
				hash |= 1 << bitIdx
			}
			bitIdx++
		}
	}

	return int64(hash), nil
}

// HammingDistance calculates the bit difference between two 64-bit perceptual hashes.
func HammingDistance(a, b int64) int {
	return bits.OnesCount64(uint64(a) ^ uint64(b))
}
