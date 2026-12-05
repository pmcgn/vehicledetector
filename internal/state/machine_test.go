package state

import (
	"testing"
	"time"

	"vehicledetector/internal/detect"
)

const (
	p = detect.Present
	a = detect.Absent
	u = detect.Unknown
)

// step is one analysis at a number of seconds after the start.
type step struct {
	at   float64
	obs  detect.State
	want detect.State
}

func run(t *testing.T, steps []step) {
	t.Helper()
	m := New(10 * time.Second)
	start := time.Unix(1000, 0)
	for _, s := range steps {
		before := m.State(0)
		changed := m.Observe(0, s.obs, start.Add(time.Duration(s.at*float64(time.Second))))
		if got := m.State(0); got != s.want {
			t.Fatalf("at %vs observing %s: state %s, want %s", s.at, s.obs, got, s.want)
		}
		if changed != (before != m.State(0)) {
			t.Fatalf("at %vs: changed=%v", s.at, changed)
		}
		if m.State(1) != u {
			t.Fatal("other vehicle affected")
		}
	}
}

func TestStartsUnknown(t *testing.T) {
	m := New(10 * time.Second)
	if m.State(0) != u || m.State(1) != u {
		t.Fatal("must start unknown")
	}
}

func TestConfirmation(t *testing.T) {
	cases := map[string][]step{
		"three observations 5s apart confirm": {{0, p, u}, {5, p, u}, {10, p, p}},
		"timer jitter is tolerated":           {{0, a, u}, {5, a, u}, {9.95, a, a}},
		"departure":                           {{0, p, u}, {5, p, u}, {10, p, p}, {15, a, p}, {20, a, p}, {25, a, a}},
		"a differing observation restarts":    {{0, p, u}, {5, a, u}, {10, p, u}, {15, p, u}, {20, p, p}},
		"returning cancels a pending change": {
			{0, a, u}, {5, a, u}, {10, a, a}, {15, p, a}, {20, a, a}, {25, p, a}, {30, p, a}, {35, p, p},
		},
	}
	for name, steps := range cases {
		t.Run(name, func(t *testing.T) { run(t, steps) })
	}
}
