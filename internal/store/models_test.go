package store

import (
	"strings"
	"testing"
	"time"

	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
)

var names = [2]string{"car1", "car2"}

func goodMetrics() Metrics {
	t := Tally{DayCorrect: 100, DayDecided: 100, NightCorrect: 100, NightDecided: 100, Total: 200}
	return Metrics{Pictures: 200, Days: 2, Cases: [4]bool{true, true, true, true}, Spots: [2]Tally{t, t}}
}

var defaults = Gates{200, 0.99, 0.05}

func TestGatesApplyPerSpot(t *testing.T) {
	if f := defaults.Check(goodMetrics(), names); len(f) != 0 {
		t.Fatal(f)
	}
	m := goodMetrics()
	// Pooled night accuracy would be 99%; spot 2 alone is 98%.
	m.Spots[1].NightCorrect = 98
	f := defaults.Check(m, names)
	if len(f) != 1 || !strings.Contains(f[0], "car2") || !strings.Contains(f[0], "night") {
		t.Fatal(f)
	}
	m = goodMetrics()
	m.Pictures, m.Days, m.Cases[3] = 10, 1, false
	m.Spots[0].Unknown = 20
	m.Spots[0].NightDecided = 0
	if f := defaults.Check(m, names); len(f) != 5 {
		t.Fatal(f)
	}
}

func TestModelsAndActivePointer(t *testing.T) {
	s := open(t)
	n := detect.FeatureLen
	lr := &detect.LogReg{Mean: make([]float64, n), Scale: make([]float64, n), Weights: make([]float64, n), Bias: 1}
	older := &Model{ID: NewID(time.Unix(1000, 0)), Spots: [2]*detect.LogReg{lr, lr}, BackboneID: "b", SpotHash: "h", Metrics: goodMetrics()}
	newer := &Model{ID: NewID(time.Unix(2000, 0)), Spots: [2]*detect.LogReg{lr, lr}, BackboneID: "b", SpotHash: "h", Metrics: goodMetrics()}
	for _, m := range []*Model{older, newer} {
		if err := s.SaveModel(m); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.Models()
	if err != nil || len(list) != 2 || list[0].ID != newer.ID {
		t.Fatal(list, err)
	}
	if s.ActiveID() != "" {
		t.Fatal("active before activation")
	}
	if err := s.SetActive(older.ID); err != nil || s.ActiveID() != older.ID {
		t.Fatal(err)
	}
	if err := s.SetActive(NewID(time.Now())); err == nil {
		t.Fatal("activated a missing model")
	}
	got, err := s.Model(older.ID)
	if err != nil || got.Usable("b", "h", defaults, names) != nil {
		t.Fatal(err)
	}
	if got.Usable("x", "h", defaults, names) == nil || got.Usable("b", "x", defaults, names) == nil {
		t.Fatal("mismatch accepted")
	}
	// The gates in force decide, not what held when the model was trained.
	if got.Usable("b", "h", Gates{500, 0.99, 0.05}, names) == nil {
		t.Fatal("stricter gates ignored")
	}
}

func TestSpotHashChangesWithSpots(t *testing.T) {
	v := [2]config.Vehicle{{Index: 1, Name: "a", Spot: config.Rect{W: 0.5, H: 0.5}}, {Index: 2, Name: "b", Spot: config.Rect{X: 0.5, W: 0.5, H: 0.5}}}
	h := SpotHash(v)
	v[1].Spot.W = 0.4
	if SpotHash(v) == h {
		t.Fatal("hash unchanged")
	}
}
