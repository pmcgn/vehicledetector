package detect

import (
	"errors"
	"image"
	"image/color"
	"io"
	"log/slog"
	"testing"

	"vehicledetector/internal/config"
)

// brightness is a fake backbone: the feature is the mean red value of the crop.
type brightness struct {
	err   error
	panic bool
}

func (b *brightness) ID() string   { return "fake" }
func (b *brightness) Close() error { return nil }
func (b *brightness) Features(img image.Image) ([]float32, error) {
	if b.panic {
		panic("boom")
	}
	var sum, n float32
	r := img.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c, _, _, _ := img.At(x, y).RGBA()
			sum += float32(c >> 8)
			n++
		}
	}
	return []float32{sum / n}, b.err
}

type models struct {
	id    string
	err   error
	loads int
}

func (m *models) ActiveID() string { return m.id }
func (m *models) Load(string) ([2]*LogReg, error) {
	m.loads++
	lr := &LogReg{Mean: []float64{128}, Scale: []float64{10}, Weights: []float64{1}}
	return [2]*LogReg{lr, lr}, m.err
}

// picture has a bright textured left half and a darker textured right half.
func picture() *image.RGBA {
	return filled(100, 40, func(x, y int) color.RGBA {
		v := uint8(40 + (x%2)*20)
		if x < 50 {
			v = uint8(190 + (x%2)*20)
		}
		return color.RGBA{v, v, v, 255}
	})
}

func analyzer(ex Extractor, m Models) *Analyzer {
	return &Analyzer{
		Spots:         [2]config.Rect{{W: 0.5, H: 1}, {X: 0.5, W: 0.5, H: 1}},
		MinConfidence: 0.9, Extractor: ex, Models: m,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func TestAnalyze(t *testing.T) {
	m := &models{}
	a := analyzer(&brightness{}, m)
	for _, o := range a.Analyze(picture()) {
		if o.State != Unknown || o.Reason != NoModel {
			t.Fatal(o)
		}
	}
	m.id = "one"
	got := a.Analyze(picture())
	if got[0].State != Present || got[1].State != Absent {
		t.Fatal(got)
	}
	a.Analyze(picture())
	if m.loads != 1 {
		t.Fatal("reloaded without a change")
	}
	m.id = "two"
	a.Analyze(picture())
	if m.loads != 2 {
		t.Fatal("new active model not loaded")
	}
	black := image.NewRGBA(image.Rect(0, 0, 100, 40))
	if got := a.Analyze(black); got[0].Reason != Dark || got[1].Reason != Dark {
		t.Fatal(got)
	}
}

func TestAnalyzeFailures(t *testing.T) {
	for name, a := range map[string]*Analyzer{
		"error": analyzer(&brightness{err: errors.New("x")}, &models{id: "m"}),
		"panic": analyzer(&brightness{panic: true}, &models{id: "m"}),
	} {
		got := a.Analyze(picture())
		if got[0].State != Unknown || got[0].Reason != Failed {
			t.Fatal(name, got)
		}
	}
	bad := analyzer(&brightness{}, &models{id: "m", err: errors.New("misses targets")})
	if bad.Ready() || bad.Analyze(picture())[0].Reason != NoModel {
		t.Fatal("unusable model used")
	}
}
