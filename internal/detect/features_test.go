//go:build cgo

package detect

import (
	"encoding/binary"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The Go preprocessing and ONNX model must reproduce the features computed in
// PyTorch at export time.
func TestParityWithExport(t *testing.T) {
	lib, dir := os.Getenv("VD_TEST_ONNX_LIB"), os.Getenv("VD_TEST_MODEL_DIR")
	if lib == "" || dir == "" {
		t.Skip("VD_TEST_ONNX_LIB and VD_TEST_MODEL_DIR not set")
	}
	rgb, err := os.ReadFile(filepath.Join(dir, "reference_rgb.bin"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "reference_features.bin"))
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, inputSize, inputSize))
	for i := 0; i < inputSize*inputSize; i++ {
		copy(img.Pix[i*4:], rgb[i*3:i*3+3])
		img.Pix[i*4+3] = 255
	}
	e, err := NewExtractor(lib, filepath.Join(dir, "backbone.onnx"))
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	got, err := e.Features(img) // same size: scaling keeps the pixels
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != FeatureLen || len(raw) != FeatureLen*4 || e.ID() == "" {
		t.Fatalf("lengths %d %d", len(got), len(raw))
	}
	var worst float64
	for i, g := range got {
		want := math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
		worst = math.Max(worst, math.Abs(float64(g-want)))
	}
	if worst > 1e-3 {
		t.Fatalf("features differ from PyTorch by up to %g", worst)
	}
}
