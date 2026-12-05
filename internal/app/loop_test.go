package app

import (
	"image"
	"io"
	"log/slog"
	"testing"
	"time"

	"vehicledetector/internal/config"
	"vehicledetector/internal/detect"
	"vehicledetector/internal/feed"
	"vehicledetector/internal/state"
	"vehicledetector/internal/store"
)

type fakeSink struct{ states [2]detect.State }

func (f *fakeSink) SetState(i int, s detect.State) { f.states[i] = s }
func (f *fakeSink) Connected() bool                { return true }

type constant struct{}

func (constant) ID() string                              { return "c" }
func (constant) Close() error                            { return nil }
func (constant) Features(image.Image) ([]float32, error) { return []float32{1}, nil }

type fakeModels struct{ id string }

func (m *fakeModels) ActiveID() string { return m.id }
func (m *fakeModels) Load(string) ([2]*detect.LogReg, error) {
	lr := func(bias float64) *detect.LogReg {
		return &detect.LogReg{Mean: []float64{1}, Scale: []float64{1}, Weights: []float64{0}, Bias: bias}
	}
	return [2]*detect.LogReg{lr(10), lr(-10)}, nil // first occupied, second empty
}

func newLoop(t *testing.T) (*loop, *fakeSink, *fakeModels) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sink := &fakeSink{[2]detect.State{detect.Unknown, detect.Unknown}}
	models := &fakeModels{"m"}
	spots := [2]config.Rect{{W: 0.5, H: 1}, {X: 0.5, W: 0.5, H: 1}}
	return &loop{
		vehicles: [2]config.Vehicle{{Name: "a", Spot: spots[0]}, {Name: "b", Spot: spots[1]}},
		interval: 5 * time.Second, feedTimeout: 10 * time.Second,
		frames:    &feed.Holder{},
		analyzer:  &detect.Analyzer{Spots: spots, MinConfidence: 0.9, Extractor: constant{}, Models: models, Log: log},
		machine:   state.New(10 * time.Second),
		publisher: sink,
		capturer:  &store.Capturer{Store: st, Enabled: true, Interval: time.Hour, MaxBytes: 1 << 20, Log: log},
		log:       log,
		states:    sink.states,
	}, sink, models
}

// put delivers a textured picture; v makes consecutive pictures differ.
func put(l *loop, v byte, at time.Time) {
	pix := make([]byte, 64*32*3)
	for i := range pix {
		pix[i] = byte((i/3%2)*120) + 60 + v%2
	}
	pix[0] = v
	l.frames.Put(64, 32, pix, at)
}

func TestConfirmedStatesAndImmediateUnknown(t *testing.T) {
	l, sink, models := newLoop(t)
	start := time.Now()
	at := func(s int) time.Time { return start.Add(time.Duration(s) * time.Second) }

	for s := 0; s <= 10; s++ {
		if s%2 == 0 {
			put(l, byte(s), at(s))
		}
		if s < 10 && sink.states[0] != detect.Unknown {
			t.Fatal("confirmed too early at", s)
		}
		l.step(at(s))
	}
	if sink.states != [2]detect.State{detect.Present, detect.Absent} {
		t.Fatal(sink.states)
	}
	saved, _ := l.capturer.Store.Pictures(false)
	if len(saved) != 2 || saved[0].Source == saved[1].Source {
		t.Fatalf("want one interval and one state change picture: %+v", saved)
	}

	l.step(at(21)) // last picture arrived at second 10
	if sink.states != [2]detect.State{detect.Unknown, detect.Unknown} || l.Status().Vehicles[0].Reason != detect.FeedLost {
		t.Fatal("feed loss", sink.states)
	}

	for s := 30; s <= 40; s++ {
		put(l, byte(s), at(s))
		l.step(at(s))
	}
	if sink.states[0] != detect.Present {
		t.Fatal("not recovered", sink.states)
	}
	models.id = ""
	put(l, 99, at(41))
	l.step(at(41))
	if sink.states != [2]detect.State{detect.Unknown, detect.Unknown} || l.Status().Vehicles[1].Reason != detect.NoModel {
		t.Fatal("missing model", sink.states)
	}
}

func TestOneStuckPictureNeverConfirms(t *testing.T) {
	l, sink, _ := newLoop(t)
	l.feedTimeout = time.Minute
	start := time.Now()
	put(l, 1, start)
	for s := 0; s <= 30; s++ {
		l.step(start.Add(time.Duration(s) * time.Second))
	}
	if sink.states != [2]detect.State{detect.Unknown, detect.Unknown} {
		t.Fatal(sink.states)
	}
}
