package state

import (
	"testing"
	"time"
)

func TestUnknownObservationNeedsConfirmation(t *testing.T) {
	// Low confidence or darkness must last, like any other change.
	run(t, []step{
		{0, p, u}, {5, p, u}, {10, p, p},
		{15, u, p}, {20, p, p}, // one uncertain picture changes nothing
		{25, u, p}, {30, u, p}, {35, u, u},
		{40, p, u}, {45, p, u}, {50, p, p},
	})
}

func TestBriefDisturbanceDoesNotChangeState(t *testing.T) {
	run(t, []step{{0, a, u}, {5, a, u}, {10, a, a}, {15, p, a}, {20, a, a}, {25, u, a}, {30, a, a}})
}

func TestForceUnknownIsImmediate(t *testing.T) {
	m := New(10 * time.Second)
	start := time.Unix(1000, 0)
	for i := range 2 {
		for s := 0; s <= 10; s += 5 {
			m.Observe(i, p, start.Add(time.Duration(s)*time.Second))
		}
	}
	m.Observe(0, a, start.Add(15*time.Second)) // a change is pending
	if changed := m.ForceUnknown(); changed != [2]bool{true, true} {
		t.Fatal(changed)
	}
	if m.State(0) != u || m.State(1) != u {
		t.Fatal("not unknown")
	}
	if changed := m.ForceUnknown(); changed != [2]bool{} {
		t.Fatal("reported a change twice")
	}
	// The pending change is forgotten: confirmation starts over.
	if m.Observe(0, a, start.Add(30*time.Second)) || m.State(0) != u {
		t.Fatal("confirmed without waiting")
	}
}
