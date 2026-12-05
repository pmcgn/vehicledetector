package detect

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"os"

	"golang.org/x/image/draw"
)

const (
	inputSize = 224
	// FeatureLen is the length of the backbone's feature vector.
	FeatureLen = 576
	// DefaultLibrary and DefaultBackbone are where the container image puts them.
	DefaultLibrary  = "/usr/lib/libonnxruntime.so"
	DefaultBackbone = "/opt/vehicledetector/backbone.onnx"
)

// Extractor turns a spot crop into a feature vector.
type Extractor interface {
	Features(img image.Image) ([]float32, error)
	// ID identifies the backbone; a model only fits the backbone it was trained on.
	ID() string
	Close() error
}

var (
	mean = [3]float32{0.485, 0.456, 0.406}
	std  = [3]float32{0.229, 0.224, 0.225}
)

// normalise writes a 224x224 RGBA image as a planar ImageNet-normalised tensor.
func normalise(img *image.RGBA, dst []float32) {
	const n = inputSize * inputSize
	for y := 0; y < inputSize; y++ {
		for x := 0; x < inputSize; x++ {
			i := img.PixOffset(img.Rect.Min.X+x, img.Rect.Min.Y+y)
			p := y*inputSize + x
			for c := 0; c < 3; c++ {
				dst[c*n+p] = (float32(img.Pix[i+c])/255 - mean[c]) / std[c]
			}
		}
	}
}

// prepare scales a crop to the input size of the network.
func prepare(src image.Image, dst []float32) {
	scaled := image.NewRGBA(image.Rect(0, 0, inputSize, inputSize))
	draw.BiLinear.Scale(scaled, scaled.Bounds(), src, src.Bounds(), draw.Src, nil)
	normalise(scaled, dst)
}

// BackboneID derives the identity of a backbone file.
func BackboneID(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read backbone: %w", err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8]), nil
}
